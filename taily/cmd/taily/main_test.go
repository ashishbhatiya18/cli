package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func TestProxySendsUpstreamHost(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, r.Host+" "+r.URL.RequestURI())
	}))
	defer up.Close()
	target, _ := url.Parse(up.URL)
	front := httptest.NewServer(proxy(target, up.Client().Transport))
	defer front.Close()

	res, err := http.Get(front.URL + "/System/Info/Public?x=1")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	if want := target.Host + " /System/Info/Public?x=1"; string(body) != want {
		t.Fatalf("got %q, want %q", body, want)
	}
}

func TestLoadConfig(t *testing.T) {
	write := func(s string) string {
		p := filepath.Join(t.TempDir(), "c.yaml")
		os.WriteFile(p, []byte(s), 0o644)
		return p
	}
	c, err := loadConfig(write(exampleConfig))
	if err != nil || c.Hostname != "taily" || len(c.Services) != 1 || c.Services[0].Port != 8096 {
		t.Fatalf("example config: %+v %v", c, err)
	}
	for bad, want := range map[string]string{
		"services: []": "no services",
		"services: [{upstream: 'https://a', port: 1}]":                                                   "no name",
		"services: [{name: a, upstream: 'a.b', port: 1}]":                                                "upstream must be",
		"services: [{name: a, upstream: 'http://a'}]":                                                    "bad port",
		"services: [{name: a, upstream: 'http://a', port: 1}, {name: b, upstream: 'http://b', port: 1}]": "both use port",
	} {
		if _, err := loadConfig(write(bad)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", bad, err, want)
		}
	}
}

func TestFirstA(t *testing.T) {
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{Response: true})
	b.StartAnswers()
	name := dnsmessage.MustNewName("jelly.ab18.in.")
	b.CNAMEResource(dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET}, dnsmessage.CNAMEResource{CNAME: name})
	b.AResource(dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET}, dnsmessage.AResource{A: [4]byte{100, 108, 211, 112}})
	msg, _ := b.Finish()
	if got := firstA(msg); got != "100.108.211.112" {
		t.Fatalf("firstA = %q", got)
	}
	if got := firstA([]byte("junk")); got != "" {
		t.Fatalf("firstA(junk) = %q", got)
	}
}
