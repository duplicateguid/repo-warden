package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/boundedexec/execguard"
)

// TestNoFileReachesForExecDirectly holds the bound on every git command of this
// package, and of gol, in place: a new call cannot be written without it.
func TestNoFileReachesForExecDirectly(t *testing.T) {
	execguard.Check(t, nil)
}

// useFakeGit puts a shell script in the place of git.
func useFakeGit(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, gitBinary), []byte("#!/bin/sh\n"+script), 0o755); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func setHasTerminal(t *testing.T, terminal bool) {
	t.Helper()
	old := hasTerminal
	hasTerminal = func() bool { return terminal }
	t.Cleanup(func() { hasTerminal = old })
}

func TestRunnerEnvironment(t *testing.T) {
	useFakeGit(t, `echo "prompt=$GIT_TERMINAL_PROMPT locks=$GIT_OPTIONAL_LOCKS args=$*"`)
	t.Setenv("GIT_TERMINAL_PROMPT", "1")
	t.Setenv("GIT_OPTIONAL_LOCKS", "1")
	tests := []struct{ command, want string }{
		{command: "status --porcelain", want: "prompt=0 locks=0 args=-C /repo status --porcelain"},
		{command: "fetch --all", want: "prompt=0 locks=1 args=-C /repo fetch --all"},
		{command: "reset --hard x", want: "prompt=0 locks=1 args=-C /repo reset --hard x"},
	}
	for _, tt := range tests {
		got, err := execRunner{}.Run(t.Context(), "/repo", strings.Fields(tt.command)...)
		if err != nil || got != tt.want {
			t.Errorf("%s: %q, %v, want %q", tt.command, got, err, tt.want)
		}
	}
}

func TestRunnerKeepsGitsAnswer(t *testing.T) {
	useFakeGit(t, "echo 'fatal: no' >&2; exit 128\n")
	out, err := execRunner{}.Run(t.Context(), "/repo", "status")
	if out != "fatal: no" || err == nil || err.Error() != "exit status 128" {
		t.Fatalf("Run() = %q, %v", out, err)
	}
	if boundedexec.Interrupted(err) {
		t.Error("a git that failed counts as interrupted")
	}
}

func TestRunnerDoesNotStartOnceTheContextEnded(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	useFakeGit(t, ": > '"+marker+"'\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, command := range []string{"status", "fetch", "stash"} {
		_, err := execRunner{}.Run(ctx, "/repo", command)
		if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "git "+command) {
			t.Errorf("%s: error = %v", command, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("git was started")
	}
}

// TestRunnerWhenTheContextEnds checks which commands stop when the caller gives
// up while they run, and which finish.
func TestRunnerWhenTheContextEnds(t *testing.T) {
	tests := []struct {
		command      string
		wantFinished bool
	}{
		{command: "status"},
		{command: "fetch"},
		{command: "stash", wantFinished: true},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			setHasTerminal(t, false)
			dir := t.TempDir()
			started, finish := filepath.Join(dir, "started"), filepath.Join(dir, "finish")
			useFakeGit(t, ": > '"+started+"'\nwhile [ ! -e '"+finish+"' ]; do sleep 0.02; done\necho finished\n")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			done := make(chan runResult, 1)
			go func() {
				out, err := execRunner{}.Run(ctx, "/repo", tt.command)
				done <- runResult{out, err}
			}()
			waitFor(t, started)
			cancel()
			want := runResult{err: context.Canceled}
			if tt.wantFinished {
				assertStillRunning(t, done)
				if err := os.WriteFile(finish, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				want = runResult{out: "finished"}
			}
			select {
			case got := <-done:
				if got.out != want.out || !errors.Is(got.err, want.err) {
					t.Errorf("Run() = %q, %v, want %q, %v", got.out, got.err, want.out, want.err)
				}
			case <-time.After(cancelBudget):
				t.Fatal("Run() did not return")
			}
		})
	}
}

type runResult struct {
	out string
	err error
}

func assertStillRunning(t *testing.T, done <-chan runResult) {
	t.Helper()
	select {
	case got := <-done:
		t.Fatalf("Run() = %q, %v before git finished", got.out, got.err)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestExplain(t *testing.T) {
	ended, cancel := context.WithDeadline(t.Context(), time.Now())
	defer cancel()
	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want string
	}{
		{name: "the command's own deadline", ctx: t.Context(), err: context.DeadlineExceeded,
			want: "git fetch: stopped after 5m0s: context deadline exceeded"},
		{name: "the caller's deadline", ctx: ended, err: context.DeadlineExceeded,
			want: "git fetch: context deadline exceeded"},
		{name: "git's own failure", ctx: ended, err: errTest, want: errTest.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := explain(tt.ctx, "git fetch", networkCall, tt.err)
			if err == nil || err.Error() != tt.want || !errors.Is(err, tt.err) {
				t.Errorf("explain() = %v, want %q", err, tt.want)
			}
		})
	}
	if err := explain(ended, "git fetch", networkCall, nil); err != nil {
		t.Errorf("explain(nil) = %v", err)
	}
}
