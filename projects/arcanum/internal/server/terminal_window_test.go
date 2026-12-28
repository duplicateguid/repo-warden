package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

// fakeTerminal writes a terminal emulator stand-in that records the directory it
// starts in and its arguments, one per line, and then runs after.
func fakeTerminal(t *testing.T, after string) (terminal, recordFile string) {
	t.Helper()
	dir := t.TempDir()
	recordFile = filepath.Join(dir, recordedArgs)
	terminal = writeScript(t, filepath.Join(dir, defaultTerminalEmulator),
		"{ pwd -P; printf '%s\\n' \"$@\"; } > "+recordFile+"\n"+after)
	return terminal, recordFile
}

func terminalOnlyServer(t *testing.T, emulator string) *Server {
	t.Helper()
	cfg := &config.Config{TerminalEmulator: emulator}
	return NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil },
		WithSessionDir(t.TempDir()), WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
}

func TestOpenTerminalWindow(t *testing.T) {
	working, record := fakeTerminal(t, "exit 0")
	slow, _ := fakeTerminal(t, "exec sleep 1")
	failing, _ := fakeTerminal(t, "exit 1")
	const kitty = "kitty"
	tests := []struct {
		name     string
		emulator string
		commands map[string]string
		argv     []string
		// grace replaces testStartGrace when set.
		grace    time.Duration
		want     string
		wantArgs []string
		wantErr  string
	}{
		{name: "the default emulator with a shell", commands: map[string]string{defaultTerminalEmulator: working}, want: defaultTerminalEmulator},
		{name: "the configured emulator", emulator: kitty, commands: map[string]string{kitty: working}, want: kitty},
		{name: "a command", commands: map[string]string{defaultTerminalEmulator: working}, argv: []string{"tool", "a b", "$(x)"},
			want: defaultTerminalEmulator, wantArgs: []string{"-e", "tool", "a b", "$(x)"}},
		{name: "Zellij is never used", commands: map[string]string{defaultTerminalEmulator: working, "zellij": failing}, want: defaultTerminalEmulator},
		{name: "an emulator that keeps running", commands: map[string]string{defaultTerminalEmulator: slow}, grace: 50 * time.Millisecond, want: defaultTerminalEmulator},
		{name: "an emulator that is not installed", emulator: kitty, wantErr: `"kitty" not found in PATH`},
		{name: "an emulator that cannot be run", commands: map[string]string{defaultTerminalEmulator: "/nonexistent/ghostty"}, wantErr: "failed to open terminal"},
		{name: "an emulator that fails at once", commands: map[string]string{defaultTerminalEmulator: failing}, wantErr: "exit status 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_ = os.Remove(record)
			useCommands(t, tt.commands)
			if tt.grace != 0 {
				useStartGrace(t, tt.grace)
			}
			dir := resolvedTempDir(t)
			got, err := terminalOnlyServer(t, tt.emulator).openTerminalWindow(dir, tt.argv...)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("openTerminalWindow = %q, %v, want %q", got, err, tt.want)
			}
			if tt.commands[tt.want] != working {
				return
			}
			want := append([]string{dir, "--working-directory=" + dir}, tt.wantArgs...)
			if args := recorded(t, record); !slices.Equal(args, want) {
				t.Errorf("started with %q, want %q", args, want)
			}
		})
	}
}

func TestOutsideService(t *testing.T) {
	const (
		emulator = "/usr/bin/ghostty"
		run      = "/usr/bin/systemd-run"
		inDir    = "--working-directory=/srv/demo"
		dollar   = "--working-directory=/srv/${HOME}"
	)
	found := map[string]string{cmdSystemdRun: run}
	scope := []string{"--user", "--scope", "--collect", "--quiet"}
	tests := []struct {
		name     string
		service  string
		commands map[string]string
		args     []string
		wantName string
		wantArgs []string
	}{
		{name: "not a service", commands: found, args: []string{inDir}, wantName: emulator, wantArgs: []string{inDir}},
		{name: "a service without systemd-run", service: "abc", args: []string{inDir}, wantName: emulator, wantArgs: []string{inDir}},
		{name: "a service", service: "abc", commands: found, args: []string{inDir, "-e", "claude", "a b"},
			wantName: run, wantArgs: append(slices.Clone(scope), "--", emulator, inDir, "-e", "claude", "a b")},
		{name: "a dollar sign is not expanded", service: "abc", commands: found, args: []string{dollar},
			wantName: run, wantArgs: append(slices.Clone(scope), flagNoExpand, "--", emulator, dollar)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useCommands(t, tt.commands)
			t.Setenv(envInvocationID, tt.service)
			name, args := outsideService(emulator, tt.args, "/usr/bin")
			if name != tt.wantName || !slices.Equal(args, tt.wantArgs) {
				t.Errorf("outsideService() = %q %q, want %q %q", name, args, tt.wantName, tt.wantArgs)
			}
		})
	}
}

// Through a stand-in for systemd-run, which runs what follows "--".
func TestOpenTerminalWindow_InService(t *testing.T) {
	terminal, record := fakeTerminal(t, "exit 0")
	run := writeScript(t, filepath.Join(t.TempDir(), cmdSystemdRun), "while [ \"$1\" != -- ]; do shift; done\nshift\nexec \"$@\"")
	useCommands(t, map[string]string{defaultTerminalEmulator: terminal, cmdSystemdRun: run})
	t.Setenv(envInvocationID, "abc")
	dir := resolvedTempDir(t)

	if _, err := terminalOnlyServer(t, "").openTerminalWindow(dir); err != nil {
		t.Fatal(err)
	}
	if args, want := recorded(t, record), []string{dir, "--working-directory=" + dir}; !slices.Equal(args, want) {
		t.Errorf("started with %q, want %q", args, want)
	}
}

// resolvedTempDir is a temporary directory as pwd -P spells it.
func resolvedTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeScript(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHandleRepoTerminal(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	t.Run("not_found", func(t *testing.T) {
		cfg := &config.Config{Repos: []config.RepoEntry{}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/nonexistent/terminal", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("want 404, got %d", resp.StatusCode)
		}
	})

	t.Run("nothing_found", func(t *testing.T) {
		saved := lookPathFn
		lookPathFn = func(name, pathEnv string) (string, error) {
			return "", fmt.Errorf("%s not found", name)
		}
		t.Cleanup(func() { lookPathFn = saved })

		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/"+id+"/terminal", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		// Terminal emulator not found → 500 with terminal error
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("want 500, got %d", resp.StatusCode)
		}
		var b map[string]string
		decodeJSON(t, resp, &b)
		if !strings.Contains(b[jsonKeyError], "not found in PATH") {
			t.Fatalf("want 'not found in PATH' error, got %q", b[jsonKeyError])
		}
	})
}

func TestHandleRepoTerminal_Paths(t *testing.T) {
	repoPath := t.TempDir()
	id := git.PathToID(repoPath)

	t.Run("terminal_found_but_fails", func(t *testing.T) {
		saved := lookPathFn
		lookPathFn = func(name, pathEnv string) (string, error) {
			return "/nonexistent/fake-" + name, nil
		}
		t.Cleanup(func() { lookPathFn = saved })

		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/"+id+"/terminal", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		// fake ghostty → exec.Start fails → 500
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("want 500, got %d", resp.StatusCode)
		}
	})

	t.Run("terminal_found", func(t *testing.T) {
		// Create a real executable so exec.Start succeeds.
		tmpDir := t.TempDir()
		fakeTerm := filepath.Join(tmpDir, "ghostty")
		if err := os.WriteFile(fakeTerm, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		saved := lookPathFn
		lookPathFn = func(name, pathEnv string) (string, error) {
			if name == "ghostty" {
				return fakeTerm, nil
			}
			return "", fmt.Errorf("%s not found", name)
		}
		t.Cleanup(func() { lookPathFn = saved })

		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/"+id+"/terminal", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want 200, got %d", resp.StatusCode)
		}
		var b map[string]string
		decodeJSON(t, resp, &b)
		if b["method"] != "terminal-emulator" {
			t.Fatalf("want method=terminal-emulator, got %q", b["method"])
		}
		if b["terminal"] != "ghostty" {
			t.Fatalf("want terminal=ghostty, got %q", b["terminal"])
		}
	})
}
