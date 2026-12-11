package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The console runs `home <args>` — this same binary — for the page, in a
// pseudo-terminal made by macOS `script`, so commands that prompt (yes/no,
// typed confirmations, passwords from /dev/tty) work as in Terminal: the page
// streams the output and sends what the user types to its stdin.

const (
	maxRunOutput = 4 << 20 // bytes of output kept per run (the newest)
	maxRuns      = 20      // finished runs kept, for reconnecting pages
)

func newToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// guard lets a request through only with the token embedded in the page this
// server served, and only from that page's origin: another site the browser
// visits can reach 127.0.0.1 but can read neither the token nor the answers.
func guard(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Home-Token")), []byte(token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

type webRun struct {
	ID      string   `json:"id"`
	Args    []string `json:"args"`
	Started string   `json:"started"`

	mu    sync.Mutex
	out   []byte
	base  int // bytes dropped from the front of out
	done  bool
	code  int
	cmd   *exec.Cmd
	stdin io.WriteCloser
}

func (r *webRun) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.out = append(r.out, p...)
	if over := len(r.out) - maxRunOutput; over > 0 {
		r.out = append([]byte(nil), r.out[over:]...)
		r.base += over
	}
	return len(p), nil
}

type webRuns struct {
	mu    sync.Mutex
	m     map[string]*webRun
	order []string
	n     int
}

func (rs *webRuns) get(w http.ResponseWriter, req *http.Request) *webRun {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	r := rs.m[req.PathValue("id")]
	if r == nil {
		http.Error(w, "no such run", http.StatusNotFound)
	}
	return r
}

func (rs *webRuns) start(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Line string `json:"line"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, 64<<10)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	args, err := splitArgs(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body.Line), "home ")))
	if err == nil && len(args) == 0 {
		err = errors.New("type a command, e.g. status")
	}
	if err == nil && args[0] == "web" {
		err = errors.New("`home web` is already running: this page")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	r := &webRun{Args: args, Started: time.Now().Format(time.RFC3339)}
	// No shell: script runs the binary with these exact arguments.
	r.cmd = exec.Command("script", append([]string{"-q", "/dev/null", exe}, args...)...)
	r.cmd.Env = append(os.Environ(), "TERM=dumb", "NO_COLOR=1")
	r.cmd.Stdout, r.cmd.Stderr = r, r
	r.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // stop ends the whole command
	if r.stdin, err = r.cmd.StdinPipe(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := r.cmd.Start(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rs.mu.Lock()
	rs.n++
	r.ID = strconv.Itoa(rs.n)
	rs.m[r.ID] = r
	rs.order = append(rs.order, r.ID)
	rs.pruneLocked()
	rs.mu.Unlock()
	go func() {
		err := r.cmd.Wait()
		r.stdin.Close() // stdin stays open while it runs: closing it would send EOF to prompts
		r.mu.Lock()
		r.done, r.code = true, r.cmd.ProcessState.ExitCode()
		if err != nil && r.code == 0 {
			r.code = -1
		}
		r.mu.Unlock()
	}()
	writeJSON(w, map[string]string{"id": r.ID})
}

// pruneLocked forgets the oldest finished runs beyond maxRuns.
func (rs *webRuns) pruneLocked() {
	for len(rs.order) > maxRuns {
		id := rs.order[0]
		r := rs.m[id]
		r.mu.Lock()
		done := r.done
		r.mu.Unlock()
		if !done {
			return
		}
		delete(rs.m, id)
		rs.order = rs.order[1:]
	}
}

// output returns what the run printed from byte offset ?from= on.
func (rs *webRuns) output(w http.ResponseWriter, req *http.Request) {
	r := rs.get(w, req)
	if r == nil {
		return
	}
	from, _ := strconv.Atoi(req.URL.Query().Get("from"))
	r.mu.Lock()
	defer r.mu.Unlock()
	end := r.base + len(r.out)
	from = max(r.base, min(from, end))
	writeJSON(w, map[string]any{
		"output": string(r.out[from-r.base:]), "next": end,
		"done": r.done, "code": r.code, "args": r.Args,
	})
}

// input sends one line to the command, as if typed and Return pressed.
func (rs *webRuns) input(w http.ResponseWriter, req *http.Request) {
	r := rs.get(w, req)
	if r == nil {
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, 64<<10)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if _, err := io.WriteString(r.stdin, body.Text+"\n"); err != nil {
		http.Error(w, "the command has finished", http.StatusConflict)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (rs *webRuns) stop(w http.ResponseWriter, req *http.Request) {
	r := rs.get(w, req)
	if r == nil {
		return
	}
	syscall.Kill(-r.cmd.Process.Pid, syscall.SIGINT) // as Ctrl-C; home rolls back what it can
	writeJSON(w, map[string]bool{"ok": true})
}

// splitArgs splits a command line like a shell does for words: spaces
// separate, '…' and "…" quote, \ escapes. Nothing is expanded.
func splitArgs(s string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inWord, quote, esc := false, rune(0), false
	for _, c := range s {
		switch {
		case esc:
			cur.WriteRune(c)
			esc = false
		case c == '\\' && quote != '\'':
			esc, inWord = true, true
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				cur.WriteRune(c)
			}
		case c == '\'' || c == '"':
			quote, inWord = c, true
		case c == ' ' || c == '\t' || c == '\n':
			if inWord {
				args = append(args, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(c)
			inWord = true
		}
	}
	if quote != 0 || esc {
		return nil, errors.New("unfinished quote or escape")
	}
	if inWord {
		args = append(args, cur.String())
	}
	return args, nil
}

type helpCommand struct {
	Usage   string `json:"usage"`   // "home stack update <node|all>"
	Summary string `json:"summary"` // what it does
	Section string `json:"section"`
}

// helpCommands lists the commands of `home help`, for the page's command box.
func helpCommands(help string) []helpCommand {
	var out []helpCommand
	section := ""
	for _, line := range strings.Split(help, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "home ") && strings.HasPrefix(line, "  "):
			usage, summary := t, ""
			if i := strings.Index(t, "  "); i > 0 {
				usage, summary = t[:i], strings.TrimSpace(t[i:])
			}
			out = append(out, helpCommand{Usage: usage, Summary: summary, Section: section})
		case t != "" && !strings.HasPrefix(line, " ") && strings.HasSuffix(t, ":"): // "Stacks:", "Deploy (node bundles):"
			section = strings.TrimSuffix(strings.SplitN(t, " (", 2)[0], ":")
		case strings.HasPrefix(line, "    ") && len(out) > 0 && !strings.HasPrefix(t, "home "):
			out[len(out)-1].Summary = strings.TrimSpace(out[len(out)-1].Summary + " " + t)
		}
	}
	return out
}
