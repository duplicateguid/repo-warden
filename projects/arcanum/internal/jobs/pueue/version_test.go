package pueue

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParseVersion(t *testing.T) {
	tests := []struct {
		out       string
		want      string
		supported bool
	}{
		{"pueue 4.0.0\n", "4.0.0", true},
		{"pueue 4.0.5", "4.0.5", true},
		{"pueued 4.0.5\n", "4.0.5", true},
		{"pueue 4.0.12\n", "4.0.12", true},
		{"pueue 3.4.1\n", "3.4.1", false},
		{"pueue 4.1.0\n", "4.1.0", false},
		{"pueue 5.0.0\n", "5.0.0", false},
		{"pueue 4.0.0-rc.1\n", "4.0.0-rc.1", false},
		{"pueue 4.0.99999999999999999999\n", "4.0.99999999999999999999", false},
		{"pueue 4.0\n", "", false},
		{"other 4.0.5\n", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.out, func(t *testing.T) {
			t.Parallel()
			got, supported := parseVersion(tt.out)
			if got != tt.want || supported != tt.supported {
				t.Errorf("parseVersion() = %q, %v; want %q, %v", got, supported, tt.want, tt.supported)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	c, f := newFake(t)
	if got, err := c.Version(t.Context()); err != nil || got != testVersion {
		t.Errorf("Version() = %q, %v", got, err)
	}
	f.write("pueue.version", "pueue 4.1.0\n")
	if got, err := c.Version(t.Context()); !errors.Is(err, ErrUnsupportedVersion) || got != "4.1.0" {
		t.Errorf("Version() = %q, %v; want ErrUnsupportedVersion", got, err)
	}
	c.environ = func() []string { return []string{"PATH=" + t.TempDir()} }
	if _, err := c.Version(t.Context()); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Version() = %v, want ErrNotInstalled", err)
	}
}

// With an unsupported version nothing is set up, started or added.
func TestUnsupportedVersionStopsEverything(t *testing.T) {
	c, f := newFake(t)
	f.write("pueue.version", "pueue 3.4.1\n")
	if err := c.Ensure(t.Context()); !errors.Is(err, ErrUnsupportedVersion) {
		t.Errorf("Ensure() = %v", err)
	}
	if _, err := os.Stat(filepath.Dir(c.paths().config)); !os.IsNotExist(err) {
		t.Errorf("the instance was made: %v", err)
	}
	if _, err := c.Add(t.Context(), GroupAgents, "abc"); !errors.Is(err, ErrUnsupportedVersion) {
		t.Errorf("Add() = %v", err)
	}
	for _, call := range f.calls() {
		if call[1] != "--version" {
			t.Errorf("unexpected call %v", call)
		}
	}
}
