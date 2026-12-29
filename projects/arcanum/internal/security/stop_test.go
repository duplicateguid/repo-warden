package security

import (
	"context"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/background"
)

// TestStopEndsTheScansOfTheScanner stops a scanner with one scan running and
// one queued.
func TestStopEndsTheScansOfTheScanner(t *testing.T) {
	tests := []struct {
		name    string
		script  string
		opts    ScanOptions
		wantErr string
	}{
		{name: "during the scan", script: hang, wantErr: "scan cancelled: interrupted by service restart"},
		{name: "during the build", script: hang, opts: ScanOptions{HasGolem: true, Rebuild: true},
			wantErr: "scan cancelled during build: interrupted by service restart"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pid := installBash(t, tt.script)
			store := tempSecurityStore(t)
			scanner := NewScanner(store, nil)
			scanner.ScanAsync(hungRepo, t.TempDir(), "main", tt.opts)
			scanner.ScanAsync(nextRepo, t.TempDir(), "main", ScanOptions{})
			awaitFile(pid)

			within(t, func() struct{} { return <-scanner.Stop() })

			requireStopped(t, pid)
			result, err := store.Get(hungRepo)
			if err != nil || result == nil {
				t.Fatalf("the scan that was stopped left no result: %v", err)
			}
			if result.Status != StatusFailed || result.Error != tt.wantErr {
				t.Errorf("result = %s, %q, want failed, %q", result.Status, result.Error, tt.wantErr)
			}
			if queued, _ := store.Get(nextRepo); queued != nil {
				t.Errorf("the queued scan left %+v, want nothing", queued)
			}
		})
	}
}

func TestScanAsyncAfterStop(t *testing.T) {
	scanner := NewScanner(tempSecurityStore(t), nil)
	<-scanner.Stop()
	scanner.ScanAsync(nextRepo, t.TempDir(), "main", ScanOptions{})
	if got := scanner.Status(nextRepo); got != StatusIdle {
		t.Errorf("Status() = %q, want idle", got)
	}
}

// TestStopFreesARequestForAFullQueue checks that nothing waits for a place in a
// queue that nobody serves any more.
func TestStopFreesARequestForAFullQueue(t *testing.T) {
	scanner := &Scanner{
		store: tempSecurityStore(t), running: map[string]*scanJob{}, log: func(string, ...any) {},
		queue: make(chan *scanRequest), work: background.NewGroup(),
	}
	asked := make(chan struct{})
	go func() {
		defer close(asked)
		scanner.ScanAsync(nextRepo, t.TempDir(), "main", ScanOptions{})
	}()
	for scanner.Status(nextRepo) == StatusIdle {
		time.Sleep(time.Millisecond)
	}
	scanner.Stop()
	within(t, func() struct{} { return <-asked })
	if got := scanner.Status(nextRepo); got != StatusIdle {
		t.Errorf("Status() = %q, want idle", got)
	}
}

// TestStopEndsAFix checks that a fix which is stopped with the service says so,
// keeps its worktree path for a resume, and has ended when Stop says it has.
func TestStopEndsAFix(t *testing.T) {
	fixer := newTestFixer(t)
	job, ok := fixer.claimFixSlot(testResumeRepoID, "test")
	if !ok {
		t.Fatal("no fix slot")
	}
	job.worktree = "/some/worktree"
	running := make(chan struct{})
	fixer.startRun(job, testResumeRepoID, "test", func(ctx context.Context) {
		fixer.executeSteps(job, testResumeRepoID, []fixStep{{status: FixFixing, message: "work", fn: func() error {
			close(running)
			<-ctx.Done()
			return ctx.Err()
		}}})
	})
	<-running

	within(t, func() struct{} { return <-fixer.Stop() })

	state, err := fixer.store.GetFixState(testResumeRepoID)
	if err != nil || state == nil {
		t.Fatalf("no saved state: %v", err)
	}
	if state.Status != FixFailed || !strings.HasPrefix(state.Error, errRestarting.Error()) || state.WorktreePath != "/some/worktree" {
		t.Errorf("state = %s, %q, worktree %q", state.Status, state.Error, state.WorktreePath)
	}
}

// TestFixAfterStop asks a stopped fixer for work. Nobody may be left waiting for
// a job that will not run.
func TestFixAfterStop(t *testing.T) {
	tests := []struct {
		name      string
		start     func(f *Fixer, repo string)
		wantState bool
	}{
		{name: "a fix fails", start: func(f *Fixer, repo string) { f.FixAsync(testResumeRepoID, repo, "main", nil) }, wantState: true},
		{name: "clearing one saves nothing", start: func(f *Fixer, _ string) { f.startDiscarding(testResumeRepoID) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixer := newTestFixer(t)
			<-fixer.Stop()
			tt.start(fixer, t.TempDir())
			job := fixer.activeJob(testResumeRepoID)
			if job == nil {
				t.Fatal("no job")
			}
			within(t, func() struct{} { return <-job.ended })
			state, err := fixer.store.GetFixState(testResumeRepoID)
			if err != nil {
				t.Fatal(err)
			}
			if (state != nil) != tt.wantState {
				t.Errorf("saved state = %+v, want one: %v", state, tt.wantState)
			}
			if tt.wantState && state.Status != FixFailed {
				t.Errorf("status = %s, want failed", state.Status)
			}
		})
	}
}
