// Package brew runs Homebrew for CLIs whose background services are brew
// services (one per formula, started by `brew services`).
package brew

import (
	"encoding/json"
	"errors"
	"io"
	"os/exec"
)

// Tap is where every formula of these CLIs lives.
const Tap = "ashishbhatiya18/tap/"

// ErrMissing is returned when Homebrew is not installed.
var ErrMissing = errors.New("Homebrew is not installed")

// Path returns the brew executable.
func Path() (string, error) {
	p, err := exec.LookPath("brew")
	if err != nil {
		return "", ErrMissing
	}
	return p, nil
}

// Run runs brew with args, its output going to stdout and stderr.
func Run(stdout, stderr io.Writer, args ...string) error {
	b, err := Path()
	if err != nil {
		return err
	}
	c := exec.Command(b, args...)
	c.Stdout, c.Stderr = stdout, stderr
	return c.Run()
}

// Installed reports whether formula is installed.
func Installed(formula string) bool {
	return Run(io.Discard, io.Discard, "list", "--formula", formula) == nil
}

// Loaded reports whether formula's service is loaded (registered with
// launchd or systemd). Interval jobs are usually loaded but not executing.
func Loaded(formula string) bool {
	b, err := Path()
	if err != nil {
		return false
	}
	out, err := exec.Command(b, "services", "info", formula, "--json").Output()
	return err == nil && loaded(out)
}

func loaded(infoJSON []byte) bool {
	var info []struct {
		Loaded bool `json:"loaded"`
	}
	return json.Unmarshal(infoJSON, &info) == nil && len(info) > 0 && info[0].Loaded
}
