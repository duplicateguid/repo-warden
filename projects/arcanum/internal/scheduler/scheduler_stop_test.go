package scheduler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
)

const (
	stopBudget  = 20 * time.Second
	stoppedLine = "Auto-sync stopped"
	uncommitted = "uncommitted.txt"
)

// realRunner is git itself. Other tests of the package leave no runner behind.
var realRunner = git.DefaultRunner()

// lockedLog is a log that can be read while it is written.
type lockedLog struct {
	mu  sync.Mutex
	log strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.log.Write(p)
}

func (l *lockedLog) contains(text string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Contains(l.log.String(), text)
}

func eventually(t *testing.T, what string, holds func() bool) {
	t.Helper()
	for deadline := time.Now().Add(stopBudget); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if holds() {
			return
		}
	}
	t.Fatalf("%s did not happen within %s", what, stopBudget)
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newHungRepo makes a repository with an uncommitted file whose remote never
// answers. The file it returns appears once a fetch has started.
func newHungRepo(t *testing.T) (repo, started string) {
	t.Helper()
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		t.Setenv(name, value)
	}
	repo = t.TempDir()
	runGit(t, repo, "init", "-b", "main")
	runGit(t, repo, "commit", "--allow-empty", "-m", "first")
	runGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	runGit(t, repo, "remote", "add", "origin", "ssh://git@host.invalid/repo.git")
	if err := os.WriteFile(filepath.Join(repo, uncommitted), []byte("work\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	started = filepath.Join(dir, "started")
	ssh := filepath.Join(dir, "ssh")
	if err := os.WriteFile(ssh, []byte("#!/bin/sh\n: > '"+started+"'\nsleep 60 &\nsleep 60\n"), 0o755); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
	t.Setenv("GIT_SSH_COMMAND", ssh)
	return repo, started
}

// TestEndingTheSchedulerStopsASync covers both ways it ends, with a git that
// would otherwise hold it for as long as the remote stays silent.
func TestEndingTheSchedulerStopsASync(t *testing.T) {
	tests := []struct {
		name string
		end  func(s *Scheduler, cancel context.CancelFunc)
	}{
		{name: "Stop", end: func(s *Scheduler, _ context.CancelFunc) { s.Stop() }},
		{name: "the context it was started with", end: func(_ *Scheduler, cancel context.CancelFunc) { cancel() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			git.SetRunner(realRunner)
			t.Cleanup(func() { git.SetRunner(nil) })
			repo, started := newHungRepo(t)
			log := &lockedLog{}
			s := New(nil, log)
			s.SetAfterSync(func(context.Context, []string, []string) { t.Error("the after-sync step ran") })
			bus := notification.NewEventBus()
			unsubscribe := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) {
				t.Errorf("published %s: %s", e.Notification.Type, e.Notification.Title)
			})
			s.SetEventBus(bus)

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			s.Start(ctx, 10*time.Millisecond, func() []string { return []string{repo} })
			eventually(t, "the fetch", func() bool { _, err := os.Stat(started); return err == nil })
			tt.end(s, cancel)
			eventually(t, "the end of the sync", func() bool { return log.contains(stoppedLine) })

			unsubscribe()
			if s.LastResult() != nil {
				t.Errorf("LastResult() = %+v, want none for a run that was stopped", s.LastResult())
			}
			if got := runGit(t, repo, "status", "--porcelain"); got != "?? "+uncommitted {
				t.Errorf("status = %q, want the uncommitted file back", got)
			}
			if got := runGit(t, repo, "stash", "list"); got != "" {
				t.Errorf("stash = %q, want none", got)
			}
		})
	}
}
