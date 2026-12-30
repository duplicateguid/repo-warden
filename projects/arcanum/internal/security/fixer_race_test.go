package security

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const cancelledByUser = "cancelled by user"

// cancelledRun starts a fix run in worktree and cancels it. The run goes on
// stopping, and saves its state once more, until release is called.
func cancelledRun(t *testing.T, f *Fixer, repo, worktree string) (release func()) {
	t.Helper()
	old, ok := f.claimFixSlot(testResumeRepoID, "test")
	if !ok {
		t.Fatal("no fix slot")
	}
	old.repoPath, old.worktree, old.branchName, old.step = repo, worktree, testFixBranch, failedStep
	running, released := make(chan struct{}), make(chan struct{})
	f.startRun(old, testResumeRepoID, "test", func(ctx context.Context) {
		close(running)
		<-ctx.Done()
		<-released
		f.failJob(old, testResumeRepoID, failedStep, ctx.Err())
	})
	within(t, func() bool { <-running; return true })
	f.Cancel(testResumeRepoID)
	return func() { close(released) }
}

// committer lets the commit step of a run commit, so that it gets as far as the
// push, which fails for want of a remote.
func committer(t *testing.T) {
	t.Helper()
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "t")
		t.Setenv("GIT_"+role+"_EMAIL", "t@example.com")
	}
}

func awaitRun(t *testing.T, job *FixJob) {
	t.Helper()
	within(t, func() bool { <-job.ended; return true })
}

// interceptBash puts a stand-in for bash first on PATH that runs cases with the
// command line in $cmd, and then hands on to the bash that was there, which
// refuses agent commands. It returns the file of installBash.
func interceptBash(t *testing.T, cases string) string {
	t.Helper()
	next, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	return installBash(t, cases+"\nexec "+shellQuote(next)+` "$@"`)
}

// A run that is cancelled while it waits for the one before it never had the
// worktree: it removes nothing, and leaves the saved state as it was.
func TestRunCancelledWhileItWaitsTouchesNothing(t *testing.T) {
	tests := []struct {
		name  string
		start func(f *Fixer, repo string)
	}{
		{name: "restart", start: func(f *Fixer, repo string) { f.RestartFixAsync(testResumeRepoID, repo, "main", nil) }},
		{name: "fix", start: func(f *Fixer, repo string) { f.FixAsync(testResumeRepoID, repo, "main", nil) }},
		{name: "resume", start: func(f *Fixer, repo string) { f.ResumeFixAsync(testResumeRepoID, repo, "main", nil) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newTestFixer(t)
			repo, worktree := failedFix(t, f)
			release := cancelledRun(t, f, repo, worktree)

			tt.start(f, repo)
			job := f.activeJob(testResumeRepoID)
			if !f.Cancel(testResumeRepoID) {
				t.Fatal("nothing to cancel")
			}
			requireResumable(t, f, worktree)
			release()
			awaitRun(t, job)

			requireResumable(t, f, worktree)
			if got := job.GetError(); got != cancelledByUser {
				t.Errorf("error = %q, want %q", got, cancelledByUser)
			}
		})
	}
}

// A resume that follows a cancelled restart works in the worktree the restart
// was to discard. The restart must not remove it, whichever of the two is
// asked for before the first run has ended.
func TestCancelledRestartLeavesTheWorktreeToTheNextRun(t *testing.T) {
	tests := []struct {
		name           string
		resumeAfterEnd bool
	}{
		{name: "resumed while the first run is stopping"},
		{name: "resumed after the first run has ended", resumeAfterEnd: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			committer(t)
			f := newTestFixer(t)
			repo, worktree := failedFix(t, f)
			release := cancelledRun(t, f, repo, worktree)
			f.RestartFixAsync(testResumeRepoID, repo, "main", nil)
			restart := f.activeJob(testResumeRepoID)
			f.Cancel(testResumeRepoID)
			if tt.resumeAfterEnd {
				release()
				awaitRun(t, restart)
			}

			f.ResumeFixAsync(testResumeRepoID, repo, "main", nil)
			resume := f.activeJob(testResumeRepoID)
			if !tt.resumeAfterEnd {
				release()
			}
			awaitRun(t, resume)

			// It goes on at the step that failed, where the push has no remote.
			requireResumable(t, f, worktree)
			if got := resume.GetError(); !strings.Contains(got, "git push failed") {
				t.Errorf("error = %q, want that of the push", got)
			}
		})
	}
}

// A restart that is cancelled once it has taken over has replaced the worktree.
// The new one is kept for a resume.
func TestRestartCancelledAfterItTookOverKeepsItsWorktree(t *testing.T) {
	f := newTestFixer(t)
	repo, worktree := failedFix(t, f)
	release := cancelledRun(t, f, repo, worktree)
	pid := interceptBash(t, `case "$cmd" in *'claude -p'*|*'copilot -p'*) `+hang+`; exit ;; esac`)

	f.RestartFixAsync(testResumeRepoID, repo, "main", nil)
	job := f.activeJob(testResumeRepoID)
	release()
	awaitFile(pid)
	f.Cancel(testResumeRepoID)
	awaitRun(t, job)

	if _, err := os.Lstat(filepath.Join(worktree, agentWork)); !os.IsNotExist(err) {
		t.Errorf("the last attempt's work is still there: %v", err)
	}
	if _, err := os.Lstat(worktree); err != nil {
		t.Errorf("the new run's worktree is gone: %v", err)
	}
	state, err := f.store.GetFixState(testResumeRepoID)
	if err != nil || state == nil || state.WorktreePath != worktree || !state.StartedAt.Equal(job.GetStartedAt()) {
		t.Errorf("state = %+v, %v, want that of the new run with its worktree", state, err)
	}
}

// A restart that is cancelled or stopped while it discards the last attempt
// has taken over: what it did is saved, not left as if there had been nothing.
func TestRestartCalledOffDuringTheDiscardIsSaved(t *testing.T) {
	tests := []struct {
		name      string
		callOff   func(f *Fixer) (ended <-chan struct{})
		wantError string
	}{
		{name: "cancel", callOff: func(f *Fixer) <-chan struct{} {
			f.Cancel(testResumeRepoID)
			return nil
		}},
		{name: "stop of the service", wantError: errRestarting.Error(), callOff: (*Fixer).Stop},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newTestFixer(t)
			repo, worktree := failedFix(t, f)
			goOn := filepath.Join(t.TempDir(), "go-on")
			// The removal of the worktree waits until the test says so.
			discarding := interceptBash(t, `case "$cmd" in *'git worktree remove'*) echo > "$HANG_PID"; `+
				`while [ ! -e '`+goOn+`' ]; do sleep 0.02; done ;; esac`)

			f.RestartFixAsync(testResumeRepoID, repo, "main", nil)
			job := f.activeJob(testResumeRepoID)
			awaitFile(discarding)
			ended := tt.callOff(f)
			if err := os.WriteFile(goOn, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			awaitRun(t, job)
			if ended != nil {
				within(t, func() struct{} { return <-ended })
			}

			if _, err := os.Lstat(worktree); !os.IsNotExist(err) {
				t.Errorf("the last attempt's worktree is still there: %v", err)
			}
			state, err := f.store.GetFixState(testResumeRepoID)
			if err != nil || state == nil {
				t.Fatalf("GetFixState() = %v, %v, want the restart's", state, err)
			}
			if state.Status != FixFailed || state.Step != 1 || !state.StartedAt.Equal(job.GetStartedAt()) {
				t.Errorf("state = %s at step %d, started %v, want the restart failed at step 1", state.Status, state.Step, state.StartedAt)
			}
			if !strings.HasPrefix(state.Error, tt.wantError) {
				t.Errorf("error = %q, want it to start with %q", state.Error, tt.wantError)
			}
		})
	}
}

// A stop of the service ends a run that waits without it touching anything.
func TestRunStoppedWhileItWaitsTouchesNothing(t *testing.T) {
	f := newTestFixer(t)
	repo, worktree := failedFix(t, f)
	release := cancelledRun(t, f, repo, worktree)
	f.RestartFixAsync(testResumeRepoID, repo, "main", nil)
	job := f.activeJob(testResumeRepoID)

	ended := f.Stop()
	release()
	within(t, func() struct{} { return <-ended })

	requireResumable(t, f, worktree)
	if got := job.GetStatus(); got != FixFailed {
		t.Errorf("status = %q, want %q", got, FixFailed)
	}
	if got := job.GetError(); !strings.HasPrefix(got, errRestarting.Error()) {
		t.Errorf("error = %q, want it to say the service restarted", got)
	}
}

// The run a resume waits for can end by removing the worktree. There is
// nothing to resume then, and the fix starts from its first step.
func TestResumeAfterTheWorktreeWasRemovedStartsFresh(t *testing.T) {
	f := newTestFixer(t)
	repo, worktree := failedFix(t, f)
	release := cancelledRun(t, f, repo, worktree)

	f.ResumeFixAsync(testResumeRepoID, repo, "main", nil)
	job := f.activeJob(testResumeRepoID)
	gitIn(t, repo, "worktree", "remove", "--force", worktree)
	release()
	awaitRun(t, job)

	// The fresh run gets as far as the agent, which the tests refuse.
	state, err := f.store.GetFixState(testResumeRepoID)
	if err != nil || state == nil || state.Step != 3 || state.WorktreePath != worktree {
		t.Errorf("state = %+v, %v, want a new run that failed at step 3", state, err)
	}
	if _, err := os.Stat(worktree); err != nil {
		t.Errorf("no new worktree: %v", err)
	}
}

// A resume passes over the steps that are done: neither the job nor its saved
// state goes back to one of them.
func TestResumeSavesOnlyTheStepThatRuns(t *testing.T) {
	const resumeStep = 3
	// A store that cannot be written logs each save, which is where the job
	// is read.
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	store := NewStoreWithDir(notADir)
	job := &FixJob{status: FixCreatingWorktree, step: resumeStep}
	var saved []int
	f := NewFixer(NewScanner(store, nil), store, func(string, ...any) { saved = append(saved, job.GetStep()) })
	var ran []int
	step := func(n int) func() error {
		return func() error { ran = append(ran, n); return nil }
	}

	f.executeStepsFrom(job, testResumeRepoID, []fixStep{
		{FixCreatingWorktree, "one", step(1)},
		{FixAnalyzing, "two", step(2)},
		{FixFixing, "three", step(3)},
	}, resumeStep)

	if want := []int{resumeStep, resumeStep + 1}; !slices.Equal(saved, want) {
		t.Errorf("saved steps = %v, want %v", saved, want)
	}
	if want := []int{resumeStep}; !slices.Equal(ran, want) {
		t.Errorf("ran steps = %v, want %v", ran, want)
	}
	if out := strings.Join(job.GetOutputSince(0), "\n"); strings.Count(out, "skipped") != resumeStep-1 {
		t.Errorf("output does not name the steps passed over:\n%s", out)
	}
}
