package security

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	agentWork     = "agent-work.txt"
	agentWorkText = "what the agent wrote and did not commit\n"
	failedStep    = 4
)

// failedFix saves the state of a fix that failed at failedStep, with a worktree
// that holds uncommitted work, and returns the repository and the worktree.
func failedFix(t *testing.T, f *Fixer) (repo, worktree string) {
	t.Helper()
	repo = newRepo(t, "repo")
	worktree = repo + "-security-fix"
	addWorktree(testFixBranch)(t, repo, worktree)
	if err := os.WriteFile(filepath.Join(worktree, agentWork), []byte(agentWorkText), 0o644); err != nil {
		t.Fatal(err)
	}
	err := f.store.SaveFixState(&FixJobState{
		RepoID:       testResumeRepoID,
		RepoPath:     repo,
		Status:       FixFailed,
		Step:         failedStep,
		Output:       []string{"[12:00:00] previous output"},
		WorktreePath: worktree,
		BranchName:   testFixBranch,
		CVEs:         []Vulnerability{{CVE: "CVE-2024-0001", Severity: SeverityHigh, Package: "pkg", Installed: "1.0.0"}},
		Error:        "git push failed",
	})
	if err != nil {
		t.Fatal(err)
	}
	return repo, worktree
}

// stoppingRun registers a run that was cancelled and has not ended, and returns
// what ends it.
func stoppingRun(t *testing.T, f *Fixer) (end func()) {
	t.Helper()
	old, ok := f.claimFixSlot(testResumeRepoID, "test")
	if !ok {
		t.Fatal("no fix slot")
	}
	old.mu.Lock()
	old.status = FixFailed
	old.mu.Unlock()
	return func() { close(old.ended) }
}

// requireResumable fails unless the saved state still offers the worktree for a
// resume at the step that failed, and the work in it is there.
func requireResumable(t *testing.T, f *Fixer, worktree string) {
	t.Helper()
	state, err := f.store.GetFixState(testResumeRepoID)
	if err != nil || state == nil {
		t.Fatalf("GetFixState() = %v, %v", state, err)
	}
	if state.Status != FixFailed || state.Step != failedStep || state.WorktreePath != worktree {
		t.Errorf("state = %s at step %d with worktree %q, want failed at step %d with %q",
			state.Status, state.Step, state.WorktreePath, failedStep, worktree)
	}
	if got, err := os.ReadFile(filepath.Join(worktree, agentWork)); err != nil || string(got) != agentWorkText {
		t.Errorf("the agent's work = %q, %v, want it kept", got, err)
	}
}

func awaitEnded(t *testing.T, f *Fixer) {
	t.Helper()
	job := f.FixStatus(testResumeRepoID)
	if job == nil || job.ended == nil {
		t.Fatal("no running job")
	}
	within(t, func() bool { <-job.ended; return true })
}

// A resume can be cancelled while it waits for the run before it to stop. What
// is saved then must still say where to resume: a state at step 1 has the next
// resume replace the worktree, and with it what the agent left uncommitted.
func TestCancelledResumeThatWaitsKeepsItsStep(t *testing.T) {
	f := newTestFixer(t)
	repo, worktree := failedFix(t, f)
	end := stoppingRun(t, f)

	f.ResumeFixAsync(testResumeRepoID, repo, "main", nil)
	if !f.Cancel(testResumeRepoID) {
		t.Fatal("nothing to cancel")
	}
	requireResumable(t, f, worktree)

	end()
	awaitEnded(t, f)
	requireResumable(t, f, worktree)

	// The next resume fails at its push, for there is no remote, and not before.
	f.ResumeFixAsync(testResumeRepoID, repo, "main", nil)
	awaitEnded(t, f)
	requireResumable(t, f, worktree)
}

// A git that was stopped did not say that the worktree is somebody else's. The
// resume fails where it was, and can be tried again.
func TestResumeWithAStoppedOwnershipCheck(t *testing.T) {
	f := newTestFixer(t)
	repo, worktree := failedFix(t, f)
	bin := t.TempDir()
	writeScript(t, filepath.Join(bin, "git"), "#!/bin/sh\nexec sleep 60\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	old := worktreeCommandTimeout
	worktreeCommandTimeout = shortTimeout
	t.Cleanup(func() { worktreeCommandTimeout = old })

	within(t, func() bool { f.ResumeFixAsync(testResumeRepoID, repo, "main", nil); return true })
	if job := f.FixStatus(testResumeRepoID); job != nil && job.ended != nil {
		within(t, func() bool { <-job.ended; return true })
	}

	requireResumable(t, f, worktree)
	if job := f.FixStatus(testResumeRepoID); job == nil || job.GetStatus() != FixFailed {
		t.Errorf("job = %+v, want it failed", job)
	}
}

// A worktree that is somebody else's is not resumed in, and not removed.
func TestResumeInAForeignWorktreeStartsFresh(t *testing.T) {
	f := newTestFixer(t)
	repo, worktree := failedFix(t, f)
	gitIn(t, worktree, "checkout", "-q", "-b", "mine")

	f.ResumeFixAsync(testResumeRepoID, repo, "main", nil)
	awaitEnded(t, f)

	state, err := f.store.GetFixState(testResumeRepoID)
	if err != nil || state == nil || state.Status != FixFailed || state.Step != 1 || state.WorktreePath != "" {
		t.Errorf("state = %+v, %v, want a fresh run that failed at step 1 and forgot the worktree", state, err)
	}
	if got, err := os.ReadFile(filepath.Join(worktree, agentWork)); err != nil || string(got) != agentWorkText {
		t.Errorf("the file there = %q, %v, want it kept", got, err)
	}
}

// A fix can be cleared or restarted while its cancelled run is still stopping.
// That run works in the worktree and saves its state when it ends, so what was
// discarded before would come back.
func TestClearAndRestartWaitForTheCancelledRun(t *testing.T) {
	// startStopping starts a run that fails, and saves its state, only when it
	// is released, and cancels it.
	startStopping := func(t *testing.T, f *Fixer, repo, worktree string) (release func()) {
		t.Helper()
		old, ok := f.claimFixSlot(testResumeRepoID, "test")
		if !ok {
			t.Fatal("no fix slot")
		}
		old.repoPath, old.worktree, old.branchName = repo, worktree, testFixBranch
		running, stopping, released := make(chan struct{}), make(chan struct{}), make(chan struct{})
		f.startRun(old, testResumeRepoID, "test", func(ctx context.Context) {
			close(running)
			<-ctx.Done()
			close(stopping)
			<-released
			f.failJob(old, testResumeRepoID, failedStep, ctx.Err())
		})
		<-running
		f.Cancel(testResumeRepoID)
		<-stopping
		return func() { close(released) }
	}
	requireGone := func(t *testing.T, worktree string) {
		t.Helper()
		if _, err := os.Lstat(worktree); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", worktree, err)
		}
	}

	t.Run("clear", func(t *testing.T) {
		f := newTestFixer(t)
		repo, worktree := failedFix(t, f)
		release := startStopping(t, f, repo, worktree)

		cleared := make(chan error, 1)
		go func() { cleared <- f.ClearFix(t.Context(), testResumeRepoID) }()
		select {
		case err := <-cleared:
			t.Fatalf("ClearFix() = %v before the cancelled run had ended", err)
		case <-time.After(50 * time.Millisecond):
		}
		if f.Cancel(testResumeRepoID) {
			t.Error("the clearing was cancelled as if it were a fix")
		}
		release()
		if err := within(t, func() error { return <-cleared }); err != nil {
			t.Fatalf("ClearFix() = %v", err)
		}

		if state, err := f.store.GetFixState(testResumeRepoID); state != nil || err != nil {
			t.Errorf("state = %+v, %v, want none", state, err)
		}
		if job := f.FixStatus(testResumeRepoID); job != nil {
			t.Errorf("job = %+v, want none", job)
		}
		requireGone(t, worktree)
	})

	t.Run("clear that is not waited for", func(t *testing.T) {
		f := newTestFixer(t)
		repo, worktree := failedFix(t, f)
		release := startStopping(t, f, repo, worktree)
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()

		if err := f.ClearFix(ctx, testResumeRepoID); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("ClearFix() = %v, want it to say that the run is still stopping", err)
		}
		if _, ok := f.claimFixSlot(testResumeRepoID, "test"); ok {
			t.Error("a fix could be started before the last one was cleared")
		}
		if job := f.FixStatus(testResumeRepoID); job != nil {
			t.Errorf("status = %+v, want none while the fix is cleared", job)
		}
		if !f.IsClearing(testResumeRepoID) {
			t.Error("IsClearing() = false, want true until the fix is cleared")
		}
		// A second request waits for the first.
		again := make(chan error, 1)
		go func() { again <- f.ClearFix(t.Context(), testResumeRepoID) }()
		release()
		if err := within(t, func() error { return <-again }); err != nil {
			t.Fatalf("second ClearFix() = %v", err)
		}
		requireGone(t, worktree)
		if f.IsClearing(testResumeRepoID) {
			t.Error("IsClearing() = true, want false once the fix is cleared")
		}
		if f.activeJob(testResumeRepoID) != nil {
			t.Error("the slot is still taken")
		}
	})

	t.Run("clear of a running fix", func(t *testing.T) {
		f := newTestFixer(t)
		repo, worktree := failedFix(t, f)
		running, ok := f.claimFixSlot(testResumeRepoID, "test")
		if !ok {
			t.Fatal("no fix slot")
		}
		running.repoPath, running.worktree, running.branchName = repo, worktree, testFixBranch
		f.startRun(running, testResumeRepoID, "test", func(ctx context.Context) { <-ctx.Done() })

		if err := within(t, func() error { return f.ClearFix(t.Context(), testResumeRepoID) }); err != nil {
			t.Fatalf("ClearFix() = %v", err)
		}
		if state, err := f.store.GetFixState(testResumeRepoID); state != nil || err != nil {
			t.Errorf("state = %+v, %v, want none", state, err)
		}
		requireGone(t, worktree)
	})

	t.Run("restart", func(t *testing.T) {
		f := newTestFixer(t)
		repo, worktree := failedFix(t, f)
		release := startStopping(t, f, repo, worktree)

		f.RestartFixAsync(testResumeRepoID, repo, "main", nil)
		// A second one is refused while the first has the slot.
		f.RestartFixAsync(testResumeRepoID, repo, "main", nil)
		job := f.FixStatus(testResumeRepoID)
		time.Sleep(50 * time.Millisecond)
		if _, err := os.Lstat(worktree); err != nil {
			t.Fatalf("the worktree was removed under the run that is stopping: %v", err)
		}
		release()
		within(t, func() bool { <-job.ended; return true })

		// The new run made a worktree of its own there.
		requireGone(t, filepath.Join(worktree, agentWork))
		state, err := f.store.GetFixState(testResumeRepoID)
		if err != nil || state == nil || !state.StartedAt.Equal(job.GetStartedAt()) || state.Step == failedStep {
			t.Errorf("state = %+v, %v, want that of the new run", state, err)
		}
	})
}

// A fix that is running and cannot be cancelled yet is not cleared from under.
func TestClearFixRefusesAFixThatJustStarted(t *testing.T) {
	f := newTestFixer(t)
	if _, ok := f.claimFixSlot(testResumeRepoID, "test"); !ok {
		t.Fatal("no fix slot")
	}
	err := f.ClearFix(t.Context(), testResumeRepoID)
	// The API tells a refusal from a clear that is under way by the context.
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		t.Errorf("ClearFix() = %v, want it refused", err)
	}
	if f.IsClearing(testResumeRepoID) {
		t.Error("IsClearing() = true, want false after a refusal")
	}
}
