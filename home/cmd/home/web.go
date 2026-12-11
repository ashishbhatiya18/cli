package main

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ashishbhatiya18/cli/common/brew"
	"github.com/ashishbhatiya18/cli/common/size"
	brconfig "github.com/ashishbhatiya18/home/internal/br/config"
	"github.com/ashishbhatiya18/home/internal/br/state"
	"github.com/ashishbhatiya18/home/internal/homecfg"
	"github.com/ashishbhatiya18/home/internal/immich"
	"github.com/ashishbhatiya18/home/internal/service"
)

// webAddr is fixed so the page can be bookmarked. Loopback only: the page
// shows file paths and account emails and has no login.
const webAddr = "127.0.0.1:11112"

//go:embed web.html
var webPage []byte

// webCmd serves the console in the foreground (until Ctrl-C): a page that
// polls /api/status for the background jobs' state.
func (a *app) webCmd(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("web", flag.ExitOnError)
	addr := fs.String("addr", webAddr, "listen address (keep it on loopback)")
	open := fs.Bool("open", true, "open the page in the browser")
	fs.Parse(args)
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("%w (is `home web` already running? see http://%s/)", err, *addr)
	}
	token, err := newToken()
	if err != nil {
		return err
	}
	page := bytes.Replace(webPage, []byte("{{TOKEN}}"), []byte(token), 1)
	runs := &webRuns{m: map[string]*webRun{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'")
		w.Write(page)
	})
	mux.HandleFunc("GET /api/commands", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, helpCommands(usage))
	})
	// Running home commands: every request carries the page's token (see guard).
	mux.Handle("POST /api/runs", guard(token, http.HandlerFunc(runs.start)))
	mux.Handle("GET /api/runs/{id}", guard(token, http.HandlerFunc(runs.output)))
	mux.Handle("POST /api/runs/{id}/input", guard(token, http.HandlerFunc(runs.input)))
	mux.Handle("POST /api/runs/{id}/stop", guard(token, http.HandlerFunc(runs.stop)))
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(a.webStatus())
	})
	srv := &http.Server{Handler: localOnly(mux), ReadHeaderTimeout: 5 * time.Second}
	go func() { <-ctx.Done(); srv.Close() }()
	url := "http://" + ln.Addr().String() + "/"
	fmt.Println("home web console at " + url + " (Ctrl-C to stop)")
	if *open {
		exec.Command("open", url).Start()
	}
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// localOnly refuses requests whose Host isn't loopback, so another site
// can't read the status through DNS rebinding.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type webJob struct {
	Name     string   `json:"name"`
	Formula  string   `json:"formula"`
	Schedule string   `json:"schedule"`
	Loaded   bool     `json:"loaded"`
	Running  bool     `json:"running"` // its process is alive: working right now
	PID      int      `json:"pid,omitempty"`
	ExitCode *int     `json:"exit_code,omitempty"`
	LastRun  string   `json:"last_run,omitempty"` // RFC 3339
	Result   string   `json:"result,omitempty"`
	Log      []string `json:"log"`
}

type webVideo struct {
	Path string `json:"path"`
	Note string `json:"note,omitempty"`
	From int64  `json:"from,omitempty"`
	To   int64  `json:"to,omitempty"`
	At   string `json:"at"`
	Res  string `json:"result"`
}

type webVideos struct {
	Configured bool       `json:"configured"`
	OnBattery  bool       `json:"on_battery"`
	Current    []string   `json:"current,omitempty"` // the videos of the running batch
	Index      int        `json:"index,omitempty"`   // the latest one started
	Total      int        `json:"total,omitempty"`
	Done       int        `json:"done"`
	Skipped    int        `json:"skipped"`
	Failed     int        `json:"failed"`
	Saved      int64      `json:"saved"`
	SavedText  string     `json:"saved_text"`
	Recent     []webVideo `json:"recent"`
}

type webStatus struct {
	Now    string    `json:"now"`
	Brew   bool      `json:"brew"`
	Jobs   []webJob  `json:"jobs"`
	Videos webVideos `json:"videos"`
}

func (a *app) webStatus() webStatus {
	st := webStatus{Now: time.Now().Format(time.RFC3339)}
	_, err := brew.Path()
	st.Brew = err == nil
	info := brewInfo()
	jobs := loadJobs()
	logDir := brewLogDir()
	for _, j := range service.Jobs {
		f := service.Formula(j)
		w := webJob{Name: j, Formula: f, Schedule: a.jobSchedule(j)}
		if i, ok := info[f]; ok {
			w.Loaded, w.Running, w.PID, w.ExitCode = i.Loaded, i.Running, i.PID, i.ExitCode
		}
		if s, ok := jobs[j]; ok {
			w.LastRun, w.Result = s.Last.Format(time.RFC3339), s.Result
		}
		switch j {
		case "check":
			w.LastRun = lastCheck()
		case "backup":
			w.LastRun, w.Result = lastBackups()
		}
		w.Log = tail(filepath.Join(logDir, f+".log"), 40)
		st.Jobs = append(st.Jobs, w)
	}
	st.Videos = a.videoStatus(st.Jobs)
	return st
}

func (a *app) jobSchedule(j string) string {
	return map[string]string{
		"backup":  "when due (br.yaml), checked every 15 min",
		"check":   "daily after " + a.cfg.Checks.DailyAt,
		"cleanup": "daily after " + a.cfg.Checks.DailyAt,
		"deploy":  "every 5 min, when a new bundle exists",
		"videos":  "whenever on AC power, checked every 5 min",
	}[j]
}

type brewService struct {
	Name     string `json:"name"`
	Loaded   bool   `json:"loaded"`
	Running  bool   `json:"running"`
	PID      int    `json:"pid"`
	ExitCode *int   `json:"exit_code"`
}

// brewInfo asks Homebrew about every job's service in one call.
func brewInfo() map[string]brewService {
	b, err := brew.Path()
	if err != nil {
		return nil
	}
	args := []string{"services", "info", "--json"}
	for _, j := range service.Jobs {
		args = append(args, service.Formula(j))
	}
	out, _ := exec.Command(b, args...).Output() // non-zero when one isn't installed; the rest still prints
	var list []brewService
	json.Unmarshal(out, &list)
	m := map[string]brewService{}
	for _, s := range list {
		m[s.Name] = s
	}
	return m
}

func brewLogDir() string {
	if p := os.Getenv("HOMEBREW_PREFIX"); p != "" {
		return filepath.Join(p, "var", "log")
	}
	if b, err := brew.Path(); err == nil {
		return filepath.Join(filepath.Dir(filepath.Dir(b)), "var", "log")
	}
	return "/opt/homebrew/var/log"
}

func lastCheck() string {
	var s struct {
		LastCheck time.Time `json:"last_check"`
	}
	b, err := os.ReadFile(filepath.Join(homecfg.StateDir(), "check.json"))
	if err != nil || json.Unmarshal(b, &s) != nil || s.LastCheck.IsZero() {
		return ""
	}
	return s.LastCheck.Format(time.RFC3339)
}

// lastBackups summarizes br's per-app state: the latest attempt and, per
// app, its last success or error.
func lastBackups() (last, result string) {
	cfg, err := brconfig.Load(brconfig.DefaultPath())
	if err != nil {
		return "", "not set up (home br setup)"
	}
	st, err := state.Load(cfg.StateDir)
	if err != nil {
		return "", err.Error()
	}
	var latest time.Time
	var parts []string
	names := make([]string, 0, len(st.Apps))
	for n := range st.Apps {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		ap := st.Apps[n]
		if ap.LastAttempt.After(latest) {
			latest = ap.LastAttempt
		}
		if ap.LastError != "" && ap.LastAttempt.After(ap.LastSuccess) {
			parts = append(parts, n+": failed: "+ap.LastError)
		} else if !ap.LastSuccess.IsZero() {
			parts = append(parts, n+": ok "+ap.LastSuccess.Format("Jan 2 15:04"))
		}
	}
	if !latest.IsZero() {
		last = latest.Format(time.RFC3339)
	}
	return last, strings.Join(parts, "; ")
}

func (a *app) videoStatus(jobs []webJob) webVideos {
	v := webVideos{Configured: a.cfg.Immich != nil, OnBattery: onBattery(), Recent: []webVideo{}}
	for _, j := range jobs {
		if j.Name == "videos" && j.Running { // the 40-line tail is too short for a 10-video batch
			v.Current, v.Index, v.Total = currentVideos(tail(filepath.Join(brewLogDir(), j.Formula+".log"), 1000))
		}
	}
	type kv struct {
		id string
		e  immich.Entry
	}
	var all []kv
	for id, e := range immich.LoadState(immichStatePath()) {
		switch e.Result {
		case "done":
			v.Done++
			v.Saved += e.From - e.To
		case "skipped":
			v.Skipped++
		case "failed":
			v.Failed++
		}
		all = append(all, kv{id, e})
	}
	v.SavedText = size.Bytes(v.Saved)
	sort.Slice(all, func(i, j int) bool { return all[i].e.At.After(all[j].e.At) })
	for i := 0; i < len(all) && i < 15; i++ {
		e := all[i].e
		p := e.Path
		if p == "" {
			p = all[i].id
		}
		v.Recent = append(v.Recent, webVideo{Path: p, Note: e.Note, From: e.From, To: e.To, At: e.At.Format(time.RFC3339), Res: e.Result})
	}
	return v
}

// "2026/12/11 05:56:36 [75/2661] /data/library/…/IMG_7904.mov (77.8 MB, owner)"
var videoLine = regexp.MustCompile(`\[(\d+)/(\d+)\] (.+) \(([^,()]+), [^()]*\)$`)

// "2026/12/11 05:59:06   ✓ [75/2661] 77.8 MB → 10.5 MB" (or – skipped, ✗)
var resultLine = regexp.MustCompile(`^\s*[✓–✗] \[(\d+)/\d+\]`)

// currentVideos lists the videos of the running batch, oldest first: each
// "[i/n] path" line not yet followed by its "✓/–/✗ [i/n]" result. A run's
// summary line ("videos: …") or a new run (another n) starts afresh.
func currentVideos(log []string) (videos []string, index, total int) {
	open := map[int]string{}
	for _, l := range log {
		if strings.HasPrefix(afterTimestamp(l), "videos: ") {
			open, index, total = map[int]string{}, 0, 0
			continue
		}
		if m := resultLine.FindStringSubmatch(afterTimestamp(l)); m != nil {
			i, _ := strconv.Atoi(m[1])
			delete(open, i)
			continue
		}
		if m := videoLine.FindStringSubmatch(l); m != nil {
			i, _ := strconv.Atoi(m[1])
			n, _ := strconv.Atoi(m[2])
			if n != total {
				open, index, total = map[int]string{}, 0, n
			}
			open[i], index = m[3]+" ("+m[4]+")", max(index, i)
		}
	}
	if len(open) == 0 {
		return nil, 0, 0
	}
	keys := make([]int, 0, len(open))
	for i := range open {
		keys = append(keys, i)
	}
	sort.Ints(keys)
	for _, i := range keys {
		videos = append(videos, open[i])
	}
	return videos, index, total
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}

// afterTimestamp drops log.Printf's "2006/01/02 15:04:05 " prefix.
func afterTimestamp(s string) string {
	if len(s) > 20 && s[4] == '/' && s[13] == ':' {
		return s[20:]
	}
	return s
}

// tail returns the last n lines of a file, reading at most its last 64 KiB.
func tail(path string, n int) []string {
	f, err := os.Open(path)
	if err != nil {
		return []string{}
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.Size() > 64<<10 {
		f.Seek(-64<<10, io.SeekEnd)
	}
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}
