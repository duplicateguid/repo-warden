package docserver

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	repoID   = "repo-1"
	repoName = "acme"
	siteURL  = "http://localhost:1313/"
)

// fakeHugo writes a script that stands in for hugo and returns its path.
func fakeHugo(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hugo")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// repoWithDocs returns a repository directory whose docs/ holds the marker.
func repoWithDocs(t *testing.T, marker string) string {
	t.Helper()
	repo := t.TempDir()
	target := filepath.Join(repo, docsDirName, marker)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func waitFor(t *testing.T, m *Manager, want Status) State {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if s := m.State(); s.Status == want {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("status = %q, want %q", m.State().Status, want)
	return State{}
}

func TestDocsDir(t *testing.T) {
	tests := []struct {
		name   string
		marker string
		want   bool
	}{
		{name: "hugo.toml", marker: "hugo.toml", want: true},
		{name: "legacy config.toml", marker: "config.toml", want: true},
		{name: "config directory", marker: filepath.Join("config", "_default", "hugo.toml"), want: true},
		{name: "docs without a site", marker: "README.md", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := repoWithDocs(t, tc.marker)
			if got := HasDocs(repo); got != tc.want {
				t.Errorf("HasDocs = %v, want %v", got, tc.want)
			}
		})
	}
	if HasDocs(t.TempDir()) {
		t.Error("a repository without docs/ must not have docs")
	}
}

func TestNormaliseURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{in: "//localhost:1313/", want: siteURL},
		{in: siteURL, want: siteURL},
	}
	for _, tc := range tests {
		if got := normaliseURL(tc.in); got != tc.want {
			t.Errorf("normaliseURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestStartRunsAndStops(t *testing.T) {
	m := NewManager()
	m.SetBinary(fakeHugo(t, `echo "Web Server is available at //localhost:1313/ (bind address 127.0.0.1)"; exec sleep 60`))

	state, err := m.Start(repoID, repoName, repoWithDocs(t, "hugo.toml"), os.Environ())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if state.RepoID != repoID || state.RepoName != repoName {
		t.Errorf("state = %+v, want repo %s/%s", state, repoID, repoName)
	}
	running := waitFor(t, m, StatusRunning)
	if running.URL != siteURL {
		t.Errorf("URL = %q, want %q", running.URL, siteURL)
	}

	if got := m.Stop(); got.Status != StatusStopped || got.RepoID != "" {
		t.Errorf("Stop = %+v, want a blank stopped state", got)
	}
	// The exit of the stopped process must not be reported as a failure.
	time.Sleep(100 * time.Millisecond)
	if got := m.State().Status; got != StatusStopped {
		t.Errorf("status after stop = %q, want %q", got, StatusStopped)
	}
}

func TestStartReplacesTheRunningServer(t *testing.T) {
	m := NewManager()
	m.SetBinary(fakeHugo(t, `echo "Web Server is available at http://localhost:1313/"; exec sleep 60`))
	repo := repoWithDocs(t, "hugo.toml")

	if _, err := m.Start("first", "first", repo, os.Environ()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, m, StatusRunning)
	if _, err := m.Start("second", "second", repo, os.Environ()); err != nil {
		t.Fatal(err)
	}
	if got := waitFor(t, m, StatusRunning); got.RepoID != "second" {
		t.Errorf("running repo = %q, want second", got.RepoID)
	}
	m.Stop()
}

func TestStartFailures(t *testing.T) {
	tests := []struct {
		name      string
		script    string
		wantError string
	}{
		{name: "hugo prints an error and exits", script: `echo "Error: module lotusdocs not found" >&2; exit 1`, wantError: "Error: module lotusdocs not found"},
		{name: "hugo exits silently", script: `exit 1`, wantError: exitedMessage},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := NewManager()
			m.SetBinary(fakeHugo(t, tc.script))
			if _, err := m.Start(repoID, repoName, repoWithDocs(t, "hugo.toml"), os.Environ()); err != nil {
				t.Fatalf("Start: %v", err)
			}
			if got := waitFor(t, m, StatusFailed); got.Error != tc.wantError || got.RepoID != repoID {
				t.Errorf("state = %+v, want error %q for %s", got, tc.wantError, repoID)
			}
		})
	}
}

func TestStartErrors(t *testing.T) {
	m := NewManager()
	if _, err := m.Start(repoID, repoName, t.TempDir(), nil); !errors.Is(err, ErrNoDocs) {
		t.Errorf("err = %v, want ErrNoDocs", err)
	}

	m.SetBinary(filepath.Join(t.TempDir(), "missing-hugo"))
	state, err := m.Start(repoID, repoName, repoWithDocs(t, "hugo.toml"), nil)
	if err == nil {
		t.Fatal("expected an error for a missing binary")
	}
	if state.Status != StatusFailed || state.Error == "" {
		t.Errorf("state = %+v, want failed with an error", state)
	}
}
