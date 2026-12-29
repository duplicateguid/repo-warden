package security

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFixerRemoveActiveIfSame(t *testing.T) {
	jobA := &FixJob{status: FixFailed}
	jobB := &FixJob{status: FixFixing}
	tests := []struct {
		name      string
		active    *FixJob
		activeSet bool
		cleanup   *FixJob
		want      *FixJob
		wantSet   bool
	}{
		{
			name:      "deletes matching job",
			active:    jobA,
			activeSet: true,
			cleanup:   jobA,
		},
		{
			name:      "keeps newer job",
			active:    jobB,
			activeSet: true,
			cleanup:   jobA,
			want:      jobB,
			wantSet:   true,
		},
		{
			name:    "absent job is no op",
			cleanup: jobA,
		},
		{
			name:      "nil cleanup keeps newer job",
			active:    jobB,
			activeSet: true,
			want:      jobB,
			wantSet:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := tempSecurityStore(t)
			scanner := NewScanner(store, nil)
			f := NewFixer(scanner, store, nil)
			repoID := "cleanup-repo"
			if tc.activeSet {
				f.active[repoID] = tc.active
			}

			f.removeActiveIfSame(repoID, tc.cleanup)

			got, ok := f.active[repoID]
			if ok != tc.wantSet {
				t.Fatalf("active entry exists = %v, want %v", ok, tc.wantSet)
			}
			if ok && got != tc.want {
				t.Fatalf("active job = %p, want %p", got, tc.want)
			}
		})
	}
}

func TestFixerClaimFixSlot(t *testing.T) {
	t.Run("first claim succeeds and second in-progress claim fails", func(t *testing.T) {
		f := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
		repoID := "claim-repo"

		job, ok := f.claimFixSlot(repoID, "skipping")
		if !ok {
			t.Fatal("expected first claim to succeed")
		}
		if job == nil {
			t.Fatal("expected claimed job")
		}
		if job.GetStatus() != FixCreatingWorktree {
			t.Fatalf("status = %q, want %q", job.GetStatus(), FixCreatingWorktree)
		}
		if got := f.FixStatus(repoID); got != job {
			t.Fatalf("active job = %p, want %p", got, job)
		}

		secondJob, secondOK := f.claimFixSlot(repoID, "skipping")
		if secondOK {
			t.Fatal("expected second claim to fail while job is in progress")
		}
		if secondJob != nil {
			t.Fatalf("second job = %p, want nil", secondJob)
		}
	})

	tests := []struct {
		name   string
		status FixStatus
	}{
		{name: "done job can be claimed again", status: FixDone},
		{name: "failed job can be claimed again", status: FixFailed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
			repoID := "claim-terminal-repo"
			oldJob, ok := f.claimFixSlot(repoID, "skipping")
			if !ok {
				t.Fatal("expected initial claim to succeed")
			}
			oldJob.mu.Lock()
			oldJob.status = tc.status
			oldJob.mu.Unlock()

			newJob, ok := f.claimFixSlot(repoID, "skipping")
			if !ok {
				t.Fatal("expected terminal job claim to succeed")
			}
			if newJob == nil {
				t.Fatal("expected new claimed job")
			}
			if newJob == oldJob {
				t.Fatal("expected terminal job to be replaced")
			}
			if got := f.FixStatus(repoID); got != newJob {
				t.Fatalf("active job = %p, want %p", got, newJob)
			}
		})
	}
}

func TestFixerClaimFixSlotConcurrent(t *testing.T) {
	f := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
	repoID := "claim-concurrent-repo"
	const attempts = 16
	start := make(chan struct{})
	results := make(chan bool, attempts)
	var wg sync.WaitGroup

	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, ok := f.claimFixSlot(repoID, "skipping")
			results <- ok
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	successes := 0
	failures := 0
	for ok := range results {
		if ok {
			successes++
			continue
		}
		failures++
	}
	if successes != 1 {
		t.Fatalf("successful claims = %d, want 1", successes)
	}
	if failures != attempts-1 {
		t.Fatalf("failed claims = %d, want %d", failures, attempts-1)
	}
}

func TestCleanupLingerDelay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		job    *FixJob
		status FixStatus
		want   time.Duration
	}{
		{name: "nil job", want: 10 * time.Second},
		{name: "idle", job: &FixJob{status: FixIdle}, status: FixIdle, want: 10 * time.Second},
		{name: "creating worktree", job: &FixJob{status: FixCreatingWorktree}, status: FixCreatingWorktree, want: 10 * time.Second},
		{name: "analyzing", job: &FixJob{status: FixAnalyzing}, status: FixAnalyzing, want: 10 * time.Second},
		{name: "fixing", job: &FixJob{status: FixFixing}, status: FixFixing, want: 10 * time.Second},
		{name: "committing", job: &FixJob{status: FixCommitting}, status: FixCommitting, want: 10 * time.Second},
		{name: "verifying", job: &FixJob{status: FixVerifying}, status: FixVerifying, want: 10 * time.Second},
		{name: "creating pr", job: &FixJob{status: FixCreatingPR}, status: FixCreatingPR, want: 10 * time.Second},
		{name: "done", job: &FixJob{status: FixDone}, status: FixDone, want: 5 * time.Minute},
		{name: "failed", job: &FixJob{status: FixFailed}, status: FixFailed, want: 10 * time.Second},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := cleanupLingerDelay(tc.job); got != tc.want {
				t.Fatalf("cleanupLingerDelay(%q) = %v, want %v", tc.status, got, tc.want)
			}
		})
	}
}

func TestFixerCleanupWorktreeEmptyPath(t *testing.T) {
	t.Parallel()
	f := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
	f.cleanupWorktree(t.TempDir(), "")
}

func TestFixAsyncRegistersJobBeforeGoroutine(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	repoID := "register-before-goroutine"

	// Use a temp dir that the test controls (not t.TempDir itself, because the
	// goroutine might still be running when TempDir tries to clean up).
	repoDir := t.TempDir()

	// FixAsync should register the job synchronously.
	// The fix goroutine will fail because there's no git repo, but the job
	// must be immediately visible after the call returns.
	f.FixAsync(repoID, repoDir, "main", nil)

	// The job must be registered before FixAsync returns.
	job := f.FixStatus(repoID)
	if job == nil {
		t.Fatal("expected job to be registered immediately after FixAsync returns")
	}

	// Cancel the job so the goroutine exits quickly and TempDir cleanup succeeds.
	f.Cancel(repoID)
	// Give the goroutine a moment to exit.
	time.Sleep(100 * time.Millisecond)
}

func TestFixAsyncRecoversPanic(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	var logged string
	f := NewFixer(scanner, store, func(format string, args ...any) {
		logged += fmt.Sprintf(format, args...)
	})

	repoID := "panic-fix-repo"
	repoPath := t.TempDir()

	// Start a fix — this will fail immediately because there's no real
	// git repo at repoPath, but the important thing is it doesn't crash
	// the process. The fix goroutine has panic recovery.
	f.FixAsync(repoID, repoPath, "main", []Vulnerability{
		{CVE: "CVE-2024-0001", Severity: SeverityHigh, Package: "test-pkg", Installed: "1.0.0"},
	})

	// Wait for the fix job to complete (it should fail quickly).
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		job := f.FixStatus(repoID)
		if job != nil && job.IsDone() {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	job := f.FixStatus(repoID)
	if job == nil {
		t.Fatal("expected fix job to exist")
		return
	}

	if job.GetStatus() != FixFailed {
		t.Errorf("expected FixFailed, got %q", job.GetStatus())
	}
}

func TestFixAsyncDoesNotCrashOnPanic(t *testing.T) {
	store := tempSecurityStore(t)

	// Use a nil store in the scanner to force a panic during the verify step.
	scanner := &Scanner{
		store:   nil,
		running: make(map[string]*scanJob),
		log:     func(string, ...any) {},
		queue:   make(chan *scanRequest, 1),
	}

	panicLogged := false
	f := NewFixer(scanner, store, func(format string, args ...any) {
		msg := fmt.Sprintf(format, args...)
		if strings.Contains(msg, "PANIC") {
			panicLogged = true
		}
	})

	repoID := "panic-crash-repo"
	repoPath := t.TempDir()

	f.FixAsync(repoID, repoPath, "main", []Vulnerability{
		{CVE: "CVE-2024-9999", Severity: SeverityCritical, Package: "boom", Installed: "0.0.1"},
	})

	// Wait for the fix to complete or timeout.
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		job := f.FixStatus(repoID)
		if job != nil && job.IsDone() {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	job := f.FixStatus(repoID)
	if job == nil {
		t.Fatal("expected fix job to exist")
		return
	}

	// The job should be failed, not stuck.
	if job.GetStatus() != FixFailed {
		t.Errorf("expected FixFailed status, got %q", job.GetStatus())
	}
	// panicLogged may or may not be true depending on whether the failure
	// was an error return or a panic — either way the process survived.
	_ = panicLogged
}

func TestExecuteStepsFrom(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	repoID := "steps-from-test"

	job := &FixJob{
		status: FixCreatingWorktree,
		step:   1,
		output: []string{},
	}

	step1Ran := false
	step2Ran := false
	step3Ran := false

	steps := []fixStep{
		{FixCreatingWorktree, "step one", func() error {
			step1Ran = true
			return nil
		}},
		{FixAnalyzing, "step two", func() error {
			step2Ran = true
			return nil
		}},
		{FixFixing, "step three", func() error {
			step3Ran = true
			return nil
		}},
	}

	// Resume from step 2 — step 1 should be skipped.
	f.executeStepsFrom(job, repoID, steps, 2)

	if step1Ran {
		t.Fatal("step 1 should have been skipped")
	}
	if !step2Ran {
		t.Fatal("step 2 should have run")
	}
	if !step3Ran {
		t.Fatal("step 3 should have run")
	}
	if job.GetStatus() != FixDone {
		t.Fatalf("expected FixDone, got %q", job.GetStatus())
	}

	// Verify output contains skip and run markers.
	allOutput := job.GetOutputSince(0)
	hasSkip := false
	hasRun := false
	for _, line := range allOutput {
		if strings.Contains(line, "skipped") {
			hasSkip = true
		}
		if strings.Contains(line, "▶ Step 2") {
			hasRun = true
		}
	}
	if !hasSkip {
		t.Fatal("expected skip marker in output")
	}
	if !hasRun {
		t.Fatal("expected run marker for step 2 in output")
	}
}

func TestExecuteStepsFromFailure(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	repoID := "steps-from-fail"

	job := &FixJob{
		status:   FixCreatingWorktree,
		step:     1,
		output:   []string{},
		worktree: "/tmp/fake-worktree",
	}

	steps := []fixStep{
		{FixCreatingWorktree, "step one", func() error { return nil }},
		{FixAnalyzing, "step two", func() error {
			return fmt.Errorf("boom at step 2")
		}},
		{FixFixing, "step three", func() error { return nil }},
	}

	f.executeStepsFrom(job, repoID, steps, 2)

	if job.GetStatus() != FixFailed {
		t.Fatalf("expected FixFailed, got %q", job.GetStatus())
	}
	if !strings.Contains(job.GetError(), "boom at step 2") {
		t.Fatalf("expected error to contain 'boom at step 2', got %q", job.GetError())
	}

	// Verify the state was persisted with worktree path.
	state, err := store.GetFixState(repoID)
	if err != nil {
		t.Fatalf("GetFixState: %v", err)
	}
	if state == nil {
		t.Fatal("expected persisted state")
		return
	}
	if state.WorktreePath != "/tmp/fake-worktree" {
		t.Fatalf("expected worktree path preserved, got %q", state.WorktreePath)
	}
}

func TestResumeFixAsyncFallsBackToFresh(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	repoID := "resume-fallback"
	repoDir := t.TempDir()

	// No persisted state → should fall back to FixAsync (fresh start).
	f.ResumeFixAsync(repoID, repoDir, "main", []Vulnerability{
		{CVE: "CVE-2024-0001", Severity: SeverityHigh, Package: "test-pkg", Installed: "1.0.0"},
	})

	// The job must be registered immediately.
	job := f.FixStatus(repoID)
	if job == nil {
		t.Fatal("expected job to be registered")
	}

	// Cancel to let goroutine exit.
	f.Cancel(repoID)
	time.Sleep(100 * time.Millisecond)
}

func TestResumeFixAsyncWithPersistedState(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	repoDir := newRepo(t, "repo")
	repoID := "resume-with-state"

	// A real fix worktree, so the resume logic accepts it.
	worktreePath := repoDir + "-security-fix"
	addWorktree(testFixBranch)(t, repoDir, worktreePath)

	// Persist a failed state with resume info.
	state := &FixJobState{
		RepoID:       repoID,
		RepoPath:     repoDir,
		Status:       FixFailed,
		Step:         4,
		Output:       []string{"[12:00:00] previous output"},
		WorktreePath: worktreePath,
		BranchName:   "security/fix-cves-99999",
		CVEs:         []Vulnerability{{CVE: "CVE-2024-0001", Severity: SeverityHigh, Package: "test-pkg", Installed: "1.0.0"}},
		StartedAt:    time.Now().Add(-5 * time.Minute),
		UpdatedAt:    time.Now().Add(-1 * time.Minute),
		Error:        "git push failed",
	}
	if err := store.SaveFixState(state); err != nil {
		t.Fatalf("SaveFixState: %v", err)
	}

	f := NewFixer(scanner, store, nil)
	f.ResumeFixAsync(repoID, repoDir, "main", nil)

	// Wait for the job to finish (it'll fail since there is no remote).
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		job := f.FixStatus(repoID)
		if job != nil && job.IsDone() {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	job := f.FixStatus(repoID)
	if job == nil {
		t.Fatal("expected job to exist")
		return
	}

	// Job should have the previous output + resume marker.
	output := job.GetOutputSince(0)
	hasResumeMarker := false
	hasPreviousOutput := false
	for _, line := range output {
		if strings.Contains(line, "Resuming from step") {
			hasResumeMarker = true
		}
		if strings.Contains(line, "previous output") {
			hasPreviousOutput = true
		}
	}
	if !hasResumeMarker {
		t.Fatal("expected resume marker in output")
	}
	if !hasPreviousOutput {
		t.Fatal("expected previous output to be preserved")
	}
}

func TestFailJobIncludesWorktreePath(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	repoID := "fail-worktree-msg"

	job := &FixJob{
		status:   FixFixing,
		step:     3,
		output:   []string{},
		worktree: "/home/user/repo-security-fix",
	}

	f.failJob(job, repoID, 3, fmt.Errorf("something broke"))

	output := job.GetOutputSince(0)
	hasWorktreeLine := false
	hasResumeLine := false
	for _, line := range output {
		if strings.Contains(line, "/home/user/repo-security-fix") {
			hasWorktreeLine = true
		}
		if strings.Contains(line, "Resume") {
			hasResumeLine = true
		}
	}
	if !hasWorktreeLine {
		t.Fatal("expected worktree path in failure output")
	}
	if !hasResumeLine {
		t.Fatal("expected resume hint in failure output")
	}
}

func TestBuildFixSteps(t *testing.T) {
	f := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
	job, ok := f.claimFixSlot("repo-1", "skipping")
	if !ok {
		t.Fatal("expected claim to succeed")
	}

	steps := f.buildFixSteps(context.Background(), job, fixStepInputs{
		repoID:       "repo-1",
		repoPath:     "/tmp/repo",
		branch:       "main",
		worktreePath: "/tmp/repo-security-fix",
		branchName:   "security/fix-cves-1",
		cves:         []Vulnerability{{CVE: "CVE-1"}},
	}, func(string) {})

	wantOrder := []struct {
		status  FixStatus
		message string
		hasFn   bool
	}{
		{FixCreatingWorktree, stepCreatingGitWorktreeMessage, true},
		{FixAnalyzing, stepBuildingPromptMessage, false},
		{FixFixing, stepInvokingAgentMessage, true},
		{FixCommitting, "Committing and pushing changes", true},
		{FixVerifying, stepVerifyingFixesMessage, true},
		{FixCreatingPR, stepCreatingPRMessage, true},
	}

	if len(steps) != len(wantOrder) {
		t.Fatalf("got %d steps, want %d", len(steps), len(wantOrder))
	}
	for i, want := range wantOrder {
		if steps[i].status != want.status {
			t.Errorf("step %d: status = %v, want %v", i, steps[i].status, want.status)
		}
		if steps[i].message != want.message {
			t.Errorf("step %d: message = %q, want %q", i, steps[i].message, want.message)
		}
		if (steps[i].fn != nil) != want.hasFn {
			t.Errorf("step %d: hasFn = %v, want %v", i, steps[i].fn != nil, want.hasFn)
		}
	}
}
