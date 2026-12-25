package server

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

const staleZellijSession = "ZELLIJ_SESSION_NAME=long-gone"

// fakeZellij writes a zellij stand-in that lists one running session and
// answers every other command with paneExit.
func fakeZellij(t *testing.T, sessions string, paneExit int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "zellij")
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = list-sessions ]; then printf '%%s' '%s'; exit 0; fi\nexit %d\n", sessions, paneExit)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWithoutZellijEnv(t *testing.T) {
	got := withoutZellijEnv([]string{"HOME=/home/u", "ZELLIJ=0", staleZellijSession, "ZELLIJ_PANE_ID=3", "SHELL=/bin/sh"})
	if want := "HOME=/home/u,SHELL=/bin/sh"; strings.Join(got, ",") != want {
		t.Errorf("withoutZellijEnv() = %v, want %s", got, want)
	}
}

func TestBuildCmdEnv_DropsInheritedZellijSession(t *testing.T) {
	t.Setenv("ZELLIJ_SESSION_NAME", "long-gone")
	for _, entry := range buildCmdEnv("/usr/bin") {
		if entry == staleZellijSession {
			t.Fatalf("buildCmdEnv kept %q", entry)
		}
	}
}

func TestOpenZellijPane(t *testing.T) {
	tests := []struct {
		name     string
		sessions string
		paneExit int
		want     string
	}{
		{name: "opens a pane in the running session", sessions: "live\n", want: "live"},
		{name: "no running session", sessions: "old EXITED\n", want: ""},
		{name: "zellij refuses the pane", sessions: "live\n", paneExit: 1, want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			zellij := fakeZellij(t, tc.sessions, tc.paneExit)
			if got := openZellijPane(zellij, t.TempDir(), os.Environ()); got != tc.want {
				t.Errorf("openZellijPane() = %q, want %q", got, tc.want)
			}
		})
	}
}

// A pane Zellij refuses must not be reported as an opened terminal: the
// handler falls back to a terminal window.
func TestHandleRepoTerminal_ZellijPane(t *testing.T) {
	tests := []struct {
		name       string
		paneExit   int
		wantMethod string
	}{
		{name: "pane opened", wantMethod: "zellij-pane"},
		{name: "pane refused falls back to a window", paneExit: 1, wantMethod: "terminal-emulator-zellij"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := t.TempDir()
			zellij := fakeZellij(t, "live\n", tc.paneExit)
			term := filepath.Join(t.TempDir(), "ghostty")
			if err := os.WriteFile(term, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			saved := lookPathFn
			lookPathFn = func(name, _ string) (string, error) {
				if name == "zellij" {
					return zellij, nil
				}
				return term, nil
			}
			t.Cleanup(func() { lookPathFn = saved })

			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
			ts := newTestServer(cfg, &mockGit{
				getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
			}, &mockScanner{}, nil)
			defer ts.Close()

			resp, err := http.Post(ts.URL+"/api/repos/"+git.PathToID(repoPath)+"/terminal", "application/json", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", resp.StatusCode)
			}
			var body map[string]string
			decodeJSON(t, resp, &body)
			if body["method"] != tc.wantMethod {
				t.Errorf("method = %q, want %q", body["method"], tc.wantMethod)
			}
		})
	}
}

// The stand-in runs the pane command as Zellij does, by argv, so a path that is
// expanded anywhere shows up as a wrong directory or a stray file.
func TestOpenZellijPane_HostilePaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("these names are not valid on Windows")
	}
	for i, name := range []string{"$(touch pwned)", "`touch pwned`", "it's", `say "hi"`, "with  space", "a;touch pwned", "$HOME"} {
		// Numbered, because t.TempDir puts the subtest name in the path and the
		// scripts below use that path unquoted.
		t.Run(fmt.Sprintf("name-%d", i), func(t *testing.T) {
			parent := t.TempDir()
			repo := filepath.Join(parent, name)
			work := filepath.Join(parent, "work")
			bin := filepath.Join(parent, "bin")
			for _, dir := range []string{repo, work, bin} {
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cwdFile := filepath.Join(bin, "cwd")
			shell := writeScript(t, filepath.Join(bin, "shell"), "pwd -P > "+cwdFile)
			zellij := writeScript(t, filepath.Join(bin, "zellij"),
				"if [ \"$1\" = list-sessions ]; then echo live; exit 0; fi\n"+
					"while [ \"$1\" != -- ]; do shift; done\nshift\ncd "+work+"\nexec \"$@\"")

			if got := openZellijPane(zellij, repo, append(os.Environ(), "SHELL="+shell)); got != "live" {
				t.Fatalf("openZellijPane() = %q, want live", got)
			}

			want, err := filepath.EvalSymlinks(repo)
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(cwdFile)
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSuffix(string(got), "\n") != want {
				t.Errorf("shell started in %q, want %q", got, want)
			}
			if stray, _ := os.ReadDir(work); len(stray) != 0 {
				t.Errorf("the path was executed: %v", stray)
			}
		})
	}
}

// A directory name that looks like an option must still be entered, and an
// empty SHELL must fall back to bash rather than run nothing.
func TestOpenZellijPane_DashPathWithoutShell(t *testing.T) {
	realBash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not available")
	}
	parent := t.TempDir()
	work := filepath.Join(parent, "work")
	bin := filepath.Join(parent, "bin")
	// "-L" is an option of cd: without "--" it would change to HOME.
	const repo = "-L"
	for _, dir := range []string{work, bin, filepath.Join(work, repo)} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cwdFile := filepath.Join(bin, "cwd")
	// Stands in for bash both as the pane command and as the fallback shell.
	writeScript(t, filepath.Join(bin, "bash"),
		"if [ \"$1\" = -c ]; then exec "+realBash+" \"$@\"; fi\npwd -P > "+cwdFile)
	zellij := writeScript(t, filepath.Join(bin, "zellij"),
		"if [ \"$1\" = list-sessions ]; then echo live; exit 0; fi\n"+
			"while [ \"$1\" != -- ]; do shift; done\nshift\ncd "+work+"\nexec \"$@\"")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	env := append(os.Environ(), "SHELL=", "HOME="+parent)
	if got := openZellijPane(zellij, repo, env); got != "live" {
		t.Fatalf("openZellijPane() = %q, want live", got)
	}

	want, err := filepath.EvalSymlinks(filepath.Join(work, repo))
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(cwdFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSuffix(string(got), "\n") != want {
		t.Errorf("shell started in %q, want %q", got, want)
	}
}

func writeScript(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
