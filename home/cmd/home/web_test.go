package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCurrentVideo(t *testing.T) {
	start := "2026/12/11 05:56:36 [75/2661] /data/library/d/IMG_7904.mov (77.8 MB, a@b.c)"
	for name, tc := range map[string]struct {
		log   []string
		want  string
		index int
	}{
		"encoding":      {[]string{"2026/12/11 05:50:00   ✓ 1 MB → 0.5 MB", start}, "/data/library/d/IMG_7904.mov (77.8 MB)", 75},
		"done":          {[]string{start, "2026/12/11 05:59:06   ✓ 77.8 MB → 10.5 MB"}, "", 0},
		"skipped":       {[]string{start, "2026/12/11 05:59:06   – skipped: low bitrate"}, "", 0},
		"failed":        {[]string{start, "2026/12/11 05:59:06   ✗ verify: length differs"}, "", 0},
		"no video line": {[]string{"2026/12/11 05:00:00 videos: 3 treated"}, "", 0},
	} {
		got, index, total := currentVideo(tc.log)
		if got != tc.want || index != tc.index || (got != "" && total != 2661) {
			t.Errorf("%s: currentVideo = %q %d/%d, want %q %d/2661", name, got, index, total, tc.want, tc.index)
		}
	}
}

func TestLocalOnly(t *testing.T) {
	h := localOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for host, want := range map[string]int{
		"127.0.0.1:11112": 200, "localhost:11112": 200, "evil.example:11112": 403, "evil.example": 403,
	} {
		r := httptest.NewRequest("GET", "/api/status", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("Host %s: %d, want %d", host, w.Code, want)
		}
	}
}

func TestSplitArgs(t *testing.T) {
	got, err := splitArgs(`auth user add bob --name "Bob Smith" --groups 'a,b' x\ y`)
	want := []string{"auth", "user", "add", "bob", "--name", "Bob Smith", "--groups", "a,b", "x y"}
	if err != nil || strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("splitArgs = %q, %v; want %q", got, err, want)
	}
	if _, err := splitArgs(`say "unfinished`); err == nil {
		t.Error("unfinished quote accepted")
	}
}

func TestHelpCommands(t *testing.T) {
	cmds := helpCommands(usage)
	if len(cmds) < 40 {
		t.Fatalf("only %d commands parsed from usage", len(cmds))
	}
	for _, c := range cmds {
		if !strings.HasPrefix(c.Usage, "home ") || strings.Contains(c.Usage, "  ") {
			t.Errorf("bad usage %q", c.Usage)
		}
	}
	if c := cmds[0]; c.Usage != "home status" || c.Section != "Overview" || c.Summary == "" {
		t.Errorf("first command = %+v", c)
	}
}

func TestGuard(t *testing.T) {
	h := guard("tok", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for name, tc := range map[string]struct {
		token, origin string
		want          int
	}{
		"ok":           {"tok", "", 200},
		"same origin":  {"tok", "http://127.0.0.1:11112", 200},
		"no token":     {"", "", 403},
		"wrong token":  {"nope", "", 403},
		"other origin": {"tok", "http://evil.example", 403},
	} {
		r := httptest.NewRequest("POST", "/api/runs", nil)
		r.Host = "127.0.0.1:11112"
		r.Header.Set("X-Home-Token", tc.token)
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: %d, want %d", name, w.Code, tc.want)
		}
	}
}
