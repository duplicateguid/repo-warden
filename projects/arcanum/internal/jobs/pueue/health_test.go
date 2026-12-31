package pueue

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstalled(t *testing.T) {
	tests := map[string]struct {
		file, holds string
		want        string
		err         error
	}{
		"both":               {want: testVersion},
		"another client":     {"pueue.version", "pueue 4.1.0\n", "4.1.0", ErrUnsupportedVersion},
		"another daemon":     {"pueued.version", "pueued 3.4.1\n", testVersion, ErrUnsupportedVersion},
		"no version printed": {"pueue.version", "", "", ErrUnsupportedVersion},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c, f := newFake(t)
			if tt.file != "" {
				f.write(tt.file, tt.holds)
			}
			version, err := c.Installed(t.Context())
			if version != tt.want || !errors.Is(err, tt.err) {
				t.Errorf("Installed() = %q, %v; want %q, %v", version, err, tt.want, tt.err)
			}
		})
	}
}

func TestRunning(t *testing.T) {
	c, f := newFake(t)
	if c.Running(t.Context()) || len(f.calls()) != 0 {
		t.Errorf("an instance that was never set up was asked: %v", f.calls())
	}
	if err := c.Ensure(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !c.Running(t.Context()) {
		t.Error("Running() = false for a pueued that answers")
	}
	if err := os.Remove(filepath.Join(f.home, runningFile)); err != nil {
		t.Fatal(err)
	}
	if c.Running(t.Context()) {
		t.Error("Running() = true for a pueued that does not")
	}
}

func TestPlainText(t *testing.T) {
	tests := map[string]struct{ stderr, want string }{
		"nothing": {"", ""},
		"plain":   {"  was already loaded\n", "was already loaded"},
		"as pueue writes it": {
			"Error: \n   0: \x1b[91mFailed to connect\x1b[0m\n\nLocation:\n   \x1b[35mpueue_lib/src/x.rs\x1b[0m:12\n\n" +
				"Backtrace omitted.\n",
			"Error: 0: Failed to connect",
		},
		"a message that names a location": {"bad Location: here", "bad Location: here"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := plainText(tt.stderr); got != tt.want {
				t.Errorf("plainText() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestErrorsAreShownPlain(t *testing.T) {
	c, f := newRunning(t, emptyStatus)
	f.write(brokenFile, "\x1b[91mboom\x1b[0m\nLocation:\n   x.rs:1\n")
	err := c.StartGroup(t.Context(), GroupCommands)
	if err == nil || !strings.HasSuffix(err.Error(), ": boom") {
		t.Errorf("StartGroup() = %q", err)
	}
}
