//go:build linux

package cmd

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/security"
	"udit.ca/arcanum/internal/terminal/host"
)

const sessionIDOfTest = "0f8fad5b-d9cb-469f-a165-70867728950e"

// script writes an executable shell script.
func script(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+text+"\n"), 0o700); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
}

// queued puts a job of a repository on file, and returns what does its work, with
// its id.
func queued(t *testing.T, repo string, job jobs.Job, input any) (*exec.Cmd, string) {
	t.Helper()
	// The path of a socket has to be short, which t.TempDir need not be.
	dir, err := os.MkdirTemp("", "c")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	plain := false
	writeTestConfig(t, &config.Config{
		Repos: []config.RepoEntry{{Path: repo}}, ServerPort: 1, TLS: config.TLSConfig{Enabled: &plain},
	})
	if err := os.Rename(config.ConfigDir(), filepath.Join(dir, filepath.Base(config.ConfigDir()))); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	job.RepoID = git.PathToID(repo)
	rec, err := jobs.NewStore().Create(jobs.Record{Job: job, RepoPath: repo, Input: data})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestJobRunProcess$")
	cmd.Env = append(os.Environ(), jobToRunEnv+"="+rec.ID)
	cmd.WaitDelay = 5 * time.Second
	return cmd, rec.ID
}

// The process of a session serves its terminal, without a daemon.
func TestJobRunServesASession(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	script(t, filepath.Join(bin, "claude"), `echo "$1 $2"; read -r line; echo "got $line"`)
	script(t, filepath.Join(bin, "login"), `eval "$3"`)
	t.Setenv("HOME", home)
	t.Setenv("SHELL", filepath.Join(bin, "login"))
	cmd, id := queued(t, t.TempDir(), jobs.Job{
		Kind: jobs.KindSession, Session: &jobs.Session{Tool: "claude", Kind: "work", ID: sessionIDOfTest},
	}, jobs.SessionInput{})
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	socket := filepath.Join(config.RunDir(), id+".sock")
	deadline := time.Now().Add(20 * time.Second)
	page, err := host.Dial(t.Context(), socket)
	for ; err != nil && time.Now().Before(deadline); page, err = host.Dial(t.Context(), socket) {
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("the session cannot be reached: %v", err)
	}
	defer func() { _ = page.Close() }()
	if err := page.WriteMessage(2, []byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	if err := page.SetReadDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	var shown strings.Builder
	for {
		_, data, err := page.ReadMessage()
		if err != nil {
			break // it has ended
		}
		shown.Write(data)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("arc job run: %v", err)
	}
	wantJob(t, id, jobs.StateDone)
	for _, want := range []string{"--session-id " + sessionIDOfTest, "got hello"} {
		if !strings.Contains(shown.String(), want) {
			t.Errorf("the page got %q, want %q", shown.String(), want)
		}
	}
}

// The fix has the daemon's saved state and the agent of the configuration.
func TestJobRunFixes(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "t")
		t.Setenv("GIT_"+role+"_EMAIL", "t@example.com")
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main", repo},
		{"-C", repo, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	shims := t.TempDir()
	script(t, filepath.Join(shims, "bash"), `case "$3" in
"claude "*) echo "agent: $3"; exit 3 ;;
"gh "*|*"gol "*) ;;
*) exec sh -c "$3" ;;
esac`)
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd, id := queued(t, repo, jobs.Job{Kind: jobs.KindFix}, security.FixRequest{
		Mode: security.FixStart, Branch: "main", CVEs: []security.Vulnerability{{CVE: "CVE-2024-0001", Package: "dep"}},
	})
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Error("arc job run succeeded, though the agent failed")
	}
	wantJob(t, id, jobs.StateFailed)
	if !strings.Contains(string(out), "agent: claude -p") {
		t.Errorf("output = %s, want that of the agent", out)
	}
	state, err := security.NewStore().GetFixState(git.PathToID(repo))
	if err != nil || state == nil || state.JobID != id || state.Status != security.FixFailed {
		t.Errorf("saved fix = %+v, %v", state, err)
	}
}

func TestConfiguredFixAgent(t *testing.T) {
	claude := &config.Config{AgentCLI: string(agentcli.Claude)}
	if got := configuredFixAgent(t.Context(), claude); got.CLI != agentcli.Claude || got.Model != claude.ClaudeModel() {
		t.Errorf("agent = %+v", got)
	}
	// The stand-in for Copilot cannot say which models it has.
	copilot := &config.Config{AgentCLI: string(agentcli.Copilot)}
	if got := configuredFixAgent(t.Context(), copilot); got.CLI != agentcli.Copilot || got.Model == "" {
		t.Errorf("agent = %+v", got)
	}
}

func TestJobFixerIsMadeAnew(t *testing.T) {
	writeTestConfig(t, &config.Config{})
	makeFixer := jobFixer(t.Context(), &config.Config{}, io.Discard)
	fixers := []*security.Fixer{makeFixer(), makeFixer()}
	if slices.Contains(fixers, nil) || fixers[0] == fixers[1] {
		t.Errorf("fixers = %v", fixers)
	}
}
