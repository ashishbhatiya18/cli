// Command taily lets devices on this network (a TV, say) use services on a
// tailnet: it joins the tailnet itself (embedded Tailscale, no tailscaled
// needed) and serves each configured service on a local port. It runs in the
// background as a Homebrew service (brew services: launchd on macOS, systemd
// on Linux).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/ashishbhatiya18/cli/common/brew"
	"golang.org/x/net/dns/dnsmessage"
	"gopkg.in/yaml.v3"
	"tailscale.com/client/local"
	"tailscale.com/tsnet"
)

var version = "dev"

// Written by install when there is no config yet.
const exampleConfig = `# taily: services on the tailnet, each served on a port of this machine.
# After editing: taily install (restarts the service)
hostname: taily # this machine's name on the tailnet
services:
  - name: jelly # Jellyfin; TV apps expect port 8096
    upstream: https://jelly.ab18.in
    port: 8096
`

const usage = `taily — use services on your tailnet from this network

Usage:
  taily install     write the config if missing, log in to Tailscale, start the brew service
  taily uninstall   stop the brew service (keeps the config and the tailnet login)
  taily serve       join the tailnet and serve every configured service on its port
  taily version

Flags:
  --config FILE   the services (default $(brew --prefix)/etc/taily/config.yaml)
  --state DIR     the tailnet login (default $(brew --prefix)/var/taily)

Logging in: the first install prints a Tailscale login URL to open. Without a
browser at hand, create an auth key instead (Tailscale admin console → Settings
→ Keys → Generate auth key; one-off, not ephemeral) and run
  TS_AUTHKEY=tskey-auth-… taily install
Then, in the console's Machines list, "Disable key expiry" on the taily machine
so it doesn't drop off the tailnet after 180 days.
`

type Config struct {
	Hostname string    `yaml:"hostname"`
	Services []Service `yaml:"services"`
}

type Service struct {
	Name     string `yaml:"name"`
	Upstream string `yaml:"upstream"` // http(s)://host[:port] on the tailnet
	Port     int    `yaml:"port"`     // local port it is served on
}

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	config := fs.String("config", "", "")
	state := fs.String("state", "", "")
	fs.Parse(os.Args[2:])

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch os.Args[1] {
	case "serve", "install":
		if *config == "" || *state == "" {
			var prefix string
			if prefix, err = brewPrefix(); err != nil {
				break
			}
			if *config == "" {
				*config = filepath.Join(prefix, "etc/taily/config.yaml")
			}
			if *state == "" {
				*state = filepath.Join(prefix, "var/taily")
			}
		}
		if os.Args[1] == "serve" {
			err = serve(ctx, *config, *state)
		} else {
			err = install(ctx, *config, *state)
		}
	case "uninstall":
		err = uninstall()
	case "version":
		fmt.Println("taily", version)
	default:
		fs.Usage()
		os.Exit(2)
	}
	if err != nil {
		log.Fatal("taily: ", err)
	}
}

func brewPrefix() (string, error) {
	b, err := brew.Path()
	if err != nil {
		return "", errors.New("Homebrew not found: install it, or pass --config and --state")
	}
	out, err := exec.Command(b, "--prefix").Output()
	if err != nil {
		return "", fmt.Errorf("brew --prefix: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func loadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &Config{Hostname: "taily"}
	if err := yaml.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(c.Services) == 0 {
		return nil, fmt.Errorf("%s: no services", path)
	}
	ports := map[int]string{}
	for _, s := range c.Services {
		u, err := url.Parse(s.Upstream)
		switch {
		case s.Name == "":
			return nil, fmt.Errorf("%s: a service has no name", path)
		case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
			return nil, fmt.Errorf("%s: %s: upstream must be http(s)://host, got %q", path, s.Name, s.Upstream)
		case s.Port < 1 || s.Port > 65535:
			return nil, fmt.Errorf("%s: %s: bad port %d", path, s.Name, s.Port)
		case ports[s.Port] != "":
			return nil, fmt.Errorf("%s: %s and %s both use port %d", path, ports[s.Port], s.Name, s.Port)
		}
		ports[s.Port] = s.Name
	}
	return c, nil
}

// up joins the tailnet. A node not logged in yet uses $TS_AUTHKEY, or prints
// a login URL and waits until someone opens it.
func up(ctx context.Context, hostname, dir string) (*tsnet.Server, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	ts := &tsnet.Server{Dir: dir, Hostname: hostname, Logf: func(string, ...any) {}, UserLogf: log.Printf}
	if _, err := ts.Up(ctx); err != nil {
		ts.Close()
		return nil, fmt.Errorf("tailscale: %w", err)
	}
	return ts, nil
}

func serve(ctx context.Context, config, dir string) error {
	c, err := loadConfig(config)
	if err != nil {
		return err
	}
	ts, err := up(ctx, c.Hostname, dir)
	if err != nil {
		return err
	}
	defer ts.Close()
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	lc, err := ts.LocalClient()
	if err != nil {
		return err
	}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ip, err := resolve(ctx, lc, host)
		if err != nil {
			return nil, err
		}
		return ts.Dial(ctx, network, net.JoinHostPort(ip, port))
	}

	errs := make(chan error, len(c.Services))
	var servers []*http.Server
	for _, s := range c.Services {
		target, _ := url.Parse(s.Upstream) // checked by loadConfig
		srv := &http.Server{Addr: fmt.Sprintf(":%d", s.Port), Handler: proxy(target, tr)}
		servers = append(servers, srv)
		log.Printf("%s: %s at http://%s:%d", s.Name, s.Upstream, lanIP(), s.Port)
		go func() { errs <- fmt.Errorf("%s: %w", s.Name, srv.ListenAndServe()) }()
	}
	select {
	case <-ctx.Done():
		err = nil
	case err = <-errs: // one failed (port taken…): stop all, so the service restarts whole
	}
	for _, srv := range servers {
		srv.Close()
	}
	return err
}

// resolve looks host up with the tailnet's DNS (MagicDNS and split DNS, which
// this machine's resolver doesn't have without the Tailscale app), then with
// the system resolver.
func resolve(ctx context.Context, lc *local.Client, host string) (string, error) {
	if net.ParseIP(host) != nil {
		return host, nil
	}
	if msg, _, err := lc.QueryDNS(ctx, host, "A"); err == nil {
		if ip := firstA(msg); ip != "" {
			return ip, nil
		}
	}
	ips, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil {
		return "", fmt.Errorf("%w (not in the tailnet's DNS either)", err)
	}
	return ips[0], nil
}

// firstA returns the first A record of a DNS response, or "".
func firstA(msg []byte) string {
	var p dnsmessage.Parser
	if _, err := p.Start(msg); err != nil || p.SkipAllQuestions() != nil {
		return ""
	}
	for {
		h, err := p.AnswerHeader()
		if err != nil {
			return ""
		}
		if h.Type != dnsmessage.TypeA {
			if p.SkipAnswer() != nil {
				return ""
			}
			continue
		}
		a, err := p.AResource()
		if err != nil {
			return ""
		}
		return net.IP(a.A[:]).String()
	}
}

// proxy forwards everything (websockets included) to target, with target's
// Host so its TLS certificate and virtual host match.
func proxy(target *url.URL, tr http.RoundTripper) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.SetXForwarded()
		},
		Transport: tr,
	}
}

func install(ctx context.Context, config, state string) error {
	if !brew.Installed("taily") {
		return errors.New("taily was not installed with Homebrew, so `brew services` cannot run it.\n" +
			"Install it with: brew install " + brew.Tap + "taily")
	}
	if _, err := os.Stat(config); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(config), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(config, []byte(exampleConfig), 0o644); err != nil {
			return err
		}
		log.Printf("wrote %s", config)
	}
	c, err := loadConfig(config)
	if err != nil {
		return err
	}
	// Log in now, in this terminal, so the service starts already on the tailnet.
	log.Print("joining the tailnet…")
	ts, err := up(ctx, c.Hostname, state)
	if err != nil {
		return err
	}
	ts.Close()

	action := "start"
	if brew.Loaded("taily") {
		action = "restart"
	}
	if err := brew.Run(os.Stdout, os.Stderr, "services", action, "taily"); err != nil {
		return err
	}
	fmt.Println("taily is running (brew services info taily). On this network:")
	for _, s := range c.Services {
		fmt.Printf("  %s: http://%s:%d\n", s.Name, lanIP(), s.Port)
	}
	if runtime.GOOS == "linux" {
		fmt.Println("To keep it running while you're logged out: sudo loginctl enable-linger $USER")
	}
	return nil
}

func uninstall() error {
	if !brew.Loaded("taily") {
		fmt.Println("taily's service is not running.")
		return nil
	}
	return brew.Run(os.Stdout, os.Stderr, "services", "stop", "taily")
}

// lanIP guesses the address other devices should use: the first private IPv4.
func lanIP() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return "<this machine's IP>"
}
