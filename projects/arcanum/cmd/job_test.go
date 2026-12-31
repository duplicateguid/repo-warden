//go:build linux

package cmd

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/jobs"
)

// jobToRunEnv has the test binary be `arc job run` for the job it names.
const jobToRunEnv = "ARCANUM_TEST_JOB_TO_RUN"

// TestJobRunProcess is not a test: the tests below run it in a process of its
// own, which they can send signals.
func TestJobRunProcess(t *testing.T) {
	id := os.Getenv(jobToRunEnv)
	if id == "" {
		t.Skip("only for the tests that start it")
	}
	rootCmd.SetArgs([]string{"job", "run", id})
	if err := Execute(); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

// jobProcess is `arc job run` for a job that runs script in a repository.
func jobProcess(t *testing.T, script string) (cmd *exec.Cmd, output *strings.Builder, repo, id string) {
	t.Helper()
	repo = t.TempDir()
	// No daemon is there to be told.
	plain := false
	writeTestConfig(t, &config.Config{
		Repos: []config.RepoEntry{{Path: repo}}, ServerPort: 1, TLS: config.TLSConfig{Enabled: &plain},
	})
	if err := os.WriteFile(filepath.Join(repo, "script.sh"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
	input, err := json.Marshal(jobs.CommandInput{Command: "git -c alias.x='!./script.sh' x"})
	if err != nil {
		t.Fatal(err)
	}
	job, err := jobs.NewStore().Create(jobs.Record{
		Job: jobs.Job{Kind: jobs.KindCommand, RepoID: git.PathToID(repo)}, RepoPath: repo, Input: input,
	})
	if err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command(os.Args[0], "-test.run=^TestJobRunProcess$")
	cmd.Env = append(os.Environ(), jobToRunEnv+"="+job.ID)
	output = &strings.Builder{}
	cmd.Stdout, cmd.Stderr = output, output
	cmd.WaitDelay = 5 * time.Second
	return cmd, output, repo, job.ID
}

func wantJob(t *testing.T, id string, want jobs.State) {
	t.Helper()
	job, err := jobs.NewStore().Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if job.State != want {
		t.Errorf("state = %s, want %s", job.State, want)
	}
}

func TestJobRun(t *testing.T) {
	for name, tt := range map[string]struct {
		script string
		want   jobs.State
		ok     bool
	}{
		"succeeds": {"echo hello", jobs.StateDone, true},
		"fails":    {"echo hello; exit 3", jobs.StateFailed, false},
	} {
		t.Run(name, func(t *testing.T) {
			cmd, output, _, id := jobProcess(t, tt.script)
			if err := cmd.Run(); (err == nil) != tt.ok {
				t.Errorf("arc job run: %v", err)
			}
			wantJob(t, id, tt.want)
			if output.String() != "hello\n" {
				t.Errorf("output = %q, want only that of the command", output)
			}
		})
	}
}

// Only a job that was asked to stop is cancelled: any other signal, such as that
// of a logout, interrupts it.
func TestJobRunIsStopped(t *testing.T) {
	for name, tt := range map[string]struct {
		asked bool
		want  jobs.State
	}{
		"as asked":            {true, jobs.StateCancelled},
		"without being asked": {false, jobs.StateInterrupted},
	} {
		t.Run(name, func(t *testing.T) { testStoppedJobRun(t, tt.asked, tt.want) })
	}
}

// testStoppedJobRun signals `arc job run`, having asked for a cancel first if
// asked. Signals that keep coming must not end arc before what it started has
// ended.
func testStoppedJobRun(t *testing.T, asked bool, want jobs.State) {
	t.Helper()
	cmd, output, repo, id := jobProcess(t, `trap "sleep 1; touch cleaned; exit 1" TERM; echo $$ >pid; while :; do sleep 0.1; done`)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := 0
	for deadline := time.Now().Add(20 * time.Second); pid == 0; time.Sleep(10 * time.Millisecond) {
		data, _ := os.ReadFile(filepath.Join(repo, "pid"))
		pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatalf("the command did not start: %s", output)
		}
	}
	if asked {
		askToCancel(t, id)
	}
	for _, signal := range []syscall.Signal{syscall.SIGTERM, syscall.SIGTERM, syscall.SIGHUP} {
		if err := cmd.Process.Signal(signal); err != nil {
			t.Error(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	var exit *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &exit) || !exit.Exited() {
		t.Errorf("arc job run: %v, want it to exit by itself", err)
	}
	wantJob(t, id, want)
	if _, err := os.Stat(filepath.Join(repo, "cleaned")); err != nil {
		t.Errorf("the command had no time to clean up: %v", err)
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("the command still runs: %v", err)
	}
}

// askToCancel records a request to cancel a job, as the daemon does before it
// signals.
func askToCancel(t *testing.T, id string) {
	t.Helper()
	_, err := jobs.NewStore().Update(id, func(rec *jobs.Record) error {
		rec.CancelAskedAt = time.Now()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestJobRunWithoutAConfiguration(t *testing.T) {
	cmd, output, _, id := jobProcess(t, "echo hello")
	if err := os.WriteFile(filepath.Join(config.ConfigDir(), "config.yaml"), []byte("repos: {"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Run(); err == nil {
		t.Error("arc job run succeeded")
	}
	wantJob(t, id, jobs.StateQueued)
	if !strings.Contains(output.String(), "config") {
		t.Errorf("output = %q, want the reason", output)
	}
}

func TestJobIsHidden(t *testing.T) {
	if cmd := jobCmd(); !cmd.Hidden {
		t.Error("arc job is listed for the user")
	}
}
