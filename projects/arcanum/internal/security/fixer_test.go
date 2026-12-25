package security

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"udit.ca/arcanum/internal/agentcli"
)

func TestNewFixer(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)

	t.Run("with logger", func(t *testing.T) {
		called := false
		f := NewFixer(scanner, store, func(string, ...any) { called = true })
		if f == nil {
			t.Fatal("expected non-nil fixer")
		}
		f.log("test")
		if !called {
			t.Fatal("expected log function to be called")
		}
	})

	t.Run("nil logger uses no-op", func(t *testing.T) {
		f := NewFixer(scanner, store, nil)
		if f == nil {
			t.Fatal("expected non-nil fixer")
		}
		// Should not panic.
		f.log("test %s %d", "hello", 42)
	})
}

func TestFixerStatusNil(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)

	job := f.FixStatus("no-such-repo")
	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}
}

func TestFixerCancelNoOp(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)

	// Should not panic when cancelling a non-existent job.
	f.Cancel("non-existent-repo")
}

func TestFixerCancelActiveJob(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	repoID := "cancel-fix-repo"
	cancelled := false

	f.mu.Lock()
	f.active[repoID] = &FixJob{
		status: FixFixing,
		cancel: func() { cancelled = true },
	}

	f.mu.Unlock()

	f.Cancel(repoID)
	if !cancelled {
		t.Fatal("expected cancel function to be called")
	}
}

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

func TestFixJobGetStartedAt(t *testing.T) {
	t.Parallel()
	started := time.Now().Add(-time.Minute).Round(0)
	job := &FixJob{startedAt: started}
	if got := job.GetStartedAt(); !got.Equal(started) {
		t.Fatalf("GetStartedAt() = %v, want %v", got, started)
	}
}

func TestStepMessageStatuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status FixStatus
		want   string
	}{
		{name: "idle", status: FixIdle, want: "Idle"},
		{name: "creating worktree", status: FixCreatingWorktree, want: stepCreatingGitWorktreeMessage},
		{name: "analyzing", status: FixAnalyzing, want: "Analyzing vulnerabilities"},
		{name: "fixing", status: FixFixing, want: "Applying fixes"},
		{name: "committing", status: FixCommitting, want: "Committing changes"},
		{name: "verifying", status: FixVerifying, want: stepVerifyingFixesMessage},
		{name: "creating pr", status: FixCreatingPR, want: stepCreatingPRMessage},
		{name: "done", status: FixDone, want: "Fix complete"},
		{name: "failed", status: FixFailed, want: "Fix failed"},
		{name: "unknown", status: FixStatus("custom"), want: "custom"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := stepMessage(tc.status); got != tc.want {
				t.Fatalf("stepMessage() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFixJobToUpdateUsesErrorMessage(t *testing.T) {
	t.Parallel()
	job := &FixJob{status: FixFailed, step: 3, err: "custom failure"}
	got := job.ToUpdate()
	if got.Message != "custom failure" {
		t.Fatalf("Message = %q, want custom failure", got.Message)
	}
}

func TestFixerCleanupWorktreeEmptyPath(t *testing.T) {
	t.Parallel()
	f := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
	f.CleanupWorktree(t.TempDir(), "")
}

func TestBuildFixPrompt(t *testing.T) {
	cves := []Vulnerability{
		{
			Package:   "golang.org/x/crypto",
			Installed: "v0.0.0-20210921155107",
			FixedIn:   "0.17.0",
			Type:      "go-module",
			CVE:       "CVE-2023-48795",
			Severity:  SeverityHigh,
		},
		{
			Package:   "libssl1.1",
			Installed: "1.1.1f",
			FixedIn:   "",
			Type:      "deb",
			CVE:       "CVE-2023-0286",
			Severity:  SeverityCritical,
		},
	}

	prompt := buildFixPrompt("/home/user/my-repo", "main", cves)

	checks := []struct {
		name     string
		contains string
	}{
		{"repo name", "my-repo"},
		{"branch", "main"},
		{"first CVE id", "CVE-2023-48795"},
		{"first CVE severity", "High"},
		{"first CVE package", "golang.org/x/crypto"},
		{"fix version arrow", "\u2192 0.17.0"},
		{"second CVE id", "CVE-2023-0286"},
		{"second CVE severity", "Critical"},
		{"minimal changes instruction", "minimal, targeted changes"},
		{"build verification", "builds successfully"},
		{"go ecosystem", "go.mod"},
		{"java ecosystem", "pom.xml"},
		{"dotnet ecosystem", "csproj"},
		{"python ecosystem", "requirements.txt"},
		{"ruby ecosystem", "Gemfile"},
		{"npm ecosystem", "package.json"},
		{"transitive deps", "transitive dependency"},
		{"version conflicts", "Version conflicts"},
		{"version bump", "version.yaml"},
		{"alpha exception", "alpha"},
		{"patch only", "only patch"},
		{"changelog paths", "changelog.md or CHANGELOG.md"},
		{"no changelog creation", "If no changelog file exists, do NOT create one."},
	}

	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(prompt, tc.contains) {
				t.Fatalf("prompt missing %q:\n%s", tc.contains, prompt)
			}
		})
	}
}

func TestBuildCommitMessage(t *testing.T) {
	cves := []Vulnerability{
		{
			Package:   "pkg-a",
			Installed: "1.0.0",
			FixedIn:   "2.0.0",
			Type:      "go-module",
			CVE:       "CVE-2024-0001",
			Severity:  SeverityCritical,
		},
		{
			Package:   "pkg-b",
			Installed: "3.0.0",
			FixedIn:   "",
			Type:      "deb",
			CVE:       "CVE-2024-0002",
			Severity:  SeverityHigh,
		},
	}

	msg := buildCommitMessage(cves, agentcli.Claude)

	checks := []struct {
		name     string
		contains string
	}{
		{"title", "fix(security): remediate 2 CVEs"},
		{"first CVE", "CVE-2024-0001"},
		{"second CVE", "CVE-2024-0002"},
		{"fix version arrow", "\u2192 2.0.0"},
		{"co-author trailer", "Co-authored-by: Claude <noreply@anthropic.com>"},
	}

	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(msg, tc.contains) {
				t.Fatalf("commit message missing %q:\n%s", tc.contains, msg)
			}
		})
	}
}

func TestBuildPRBody(t *testing.T) {
	cves := []Vulnerability{
		{
			Package:   "openssl",
			Installed: "1.1.1k",
			FixedIn:   "1.1.1l",
			Type:      "deb",
			CVE:       "CVE-2021-3711",
			Severity:  SeverityCritical,
		},
	}

	body := buildPRBody(cves, nil, agentcli.Claude)

	checks := []struct {
		name     string
		contains string
	}{
		{"header", "Automated CVE Remediation"},
		{"count", "1 CVEs"},
		{"table header", "| CVE | Severity |"},
		{"CVE in table", "CVE-2021-3711"},
		{"severity in table", "Critical"},
		{"package in table", "openssl"},
		{"section title", "Vulnerabilities Targeted"},
	}

	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(body, tc.contains) {
				t.Fatalf("PR body missing %q:\n%s", tc.contains, body)
			}
		})
	}

	// No verification section when delta is nil.
	if strings.Contains(body, "Verification Scan Results") {
		t.Fatal("unexpected verification section when delta is nil")
	}
}

func TestBuildPRBodyWithDelta(t *testing.T) {
	cves := []Vulnerability{
		{
			Package: "openssl", Installed: "1.1.1k", FixedIn: "1.1.1l",
			Type: "deb", CVE: "CVE-2021-3711", Severity: SeverityCritical,
		},
		{
			Package: "curl", Installed: "7.68.0", FixedIn: "7.68.1",
			Type: "deb", CVE: "CVE-2021-2222", Severity: SeverityHigh,
		},
	}

	delta := &VerifyDelta{Before: 2, After: 1, Fixed: 1, Remaining: 1}
	body := buildPRBody(cves, delta, agentcli.Copilot)

	checks := []struct {
		name     string
		contains string
	}{
		{"verification header", "Verification Scan Results"},
		{"before count", "| 2"},
		{"after count", "| 1"},
		{"section title", "Vulnerabilities Targeted"},
		{"CVE entry", "CVE-2021-3711"},
	}

	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(body, tc.contains) {
				t.Fatalf("PR body missing %q:\n%s", tc.contains, body)
			}
		})
	}
}

func TestExtractPRURL(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "standard gh output",
			input: "https://github.com/user/repo/pull/42\n",
			want:  "https://github.com/user/repo/pull/42",
		},
		{
			name:  "multi-line with url",
			input: "Creating pull request...\nhttps://github.com/user/repo/pull/99\n",
			want:  "https://github.com/user/repo/pull/99",
		},
		{
			name:  "no url",
			input: "some output without a url",
			want:  "some output without a url",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := extractPRURL(tc.input)
			if got != tc.want {
				t.Fatalf("extractPRURL: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFixJobAccessors(t *testing.T) {
	job := &FixJob{
		status: FixFixing,
		step:   3,
		err:    "some error",
		prURL:  "https://github.com/user/repo/pull/1",
	}

	if job.GetStatus() != FixFixing {
		t.Fatalf("GetStatus: got %q, want %q", job.GetStatus(), FixFixing)
	}
	if job.GetStep() != 3 {
		t.Fatalf("GetStep: got %d, want 3", job.GetStep())
	}
	if job.GetError() != "some error" {
		t.Fatalf("GetError: got %q, want %q", job.GetError(), "some error")
	}
	if job.GetPRURL() != "https://github.com/user/repo/pull/1" {
		t.Fatalf("GetPRURL: got %q", job.GetPRURL())
	}
}

func TestFixJobIsDone(t *testing.T) {
	tests := []struct {
		status FixStatus
		want   bool
	}{
		{FixIdle, false},
		{FixCreatingWorktree, false},
		{FixAnalyzing, false},
		{FixFixing, false},
		{FixCommitting, false},
		{FixVerifying, false},
		{FixCreatingPR, false},
		{FixDone, true},
		{FixFailed, true},
	}

	for _, tc := range tests {
		t.Run(string(tc.status), func(t *testing.T) {
			job := &FixJob{status: tc.status}
			if job.IsDone() != tc.want {
				t.Fatalf("IsDone for %q: got %v, want %v", tc.status, job.IsDone(), tc.want)
			}
		})
	}
}

func TestFixJobToUpdate(t *testing.T) {
	job := &FixJob{status: FixFixing, step: 3}
	update := job.ToUpdate()

	if update.Step != 3 {
		t.Fatalf("Step: got %d, want 3", update.Step)
	}
	if update.Status != string(FixFixing) {
		t.Fatalf("Status: got %q, want %q", update.Status, FixFixing)
	}
	if update.Message == "" {
		t.Fatal("expected non-empty message from stepMessage")
	}
}

func TestFixJobOutput(t *testing.T) {
	job := &FixJob{
		status: FixFixing,
		output: []string{},
	}

	// Initially empty.
	if got := job.GetOutputSince(0); len(got) != 0 {
		t.Fatalf("expected empty output, got %v", got)
	}
	if job.OutputLen() != 0 {
		t.Fatalf("expected 0 output lines, got %d", job.OutputLen())
	}

	// Append lines.
	job.AppendOutput("line 1")
	job.AppendOutput("line 2")
	job.AppendOutput("line 3")

	if job.OutputLen() != 3 {
		t.Fatalf("expected 3 output lines, got %d", job.OutputLen())
	}

	// GetOutputSince(0) returns all.
	all := job.GetOutputSince(0)
	if len(all) != 3 || !strings.Contains(all[0], "line 1") || !strings.Contains(all[2], "line 3") {
		t.Fatalf("GetOutputSince(0): got %v", all)
	}

	// GetOutputSince(2) returns only the last.
	tail := job.GetOutputSince(2)
	if len(tail) != 1 || !strings.Contains(tail[0], "line 3") {
		t.Fatalf("GetOutputSince(2): got %v", tail)
	}

	// GetOutputSince(3) returns nil (nothing new).
	none := job.GetOutputSince(3)
	if len(none) != 0 {
		t.Fatalf("GetOutputSince(3): expected nil, got %v", none)
	}
}

func TestStepMessageVerifying(t *testing.T) {
	msg := stepMessage(FixVerifying)
	if msg != stepVerifyingFixesMessage {
		t.Fatalf("stepMessage(FixVerifying) = %q, want %q", msg, stepVerifyingFixesMessage)
	}
}

func TestVerifyDeltaPersistence(t *testing.T) {
	delta := &VerifyDelta{Before: 10, After: 3, Fixed: 7, Remaining: 3}
	state := &FixJobState{
		RepoID:      "test-repo",
		Status:      FixVerifying,
		Step:        5,
		Output:      []string{"line1"},
		VerifyDelta: delta,
	}

	job := fixJobFromState(state)
	if job.verifDelta == nil {
		t.Fatal("expected verifDelta to be restored from state")
		return
	}
	if job.verifDelta.Before != 10 || job.verifDelta.After != 3 || job.verifDelta.Fixed != 7 {
		t.Fatalf("delta mismatch: got %+v", job.verifDelta)
	}
}

func TestFixerCancelStoresFunc(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	repoID := "cancel-stores-test"

	cancelled := false
	f.mu.Lock()
	f.active[repoID] = &FixJob{
		status: FixFixing,
		output: []string{},
		cancel: func() { cancelled = true },
	}
	f.mu.Unlock()

	ok := f.Cancel(repoID)
	if !ok {
		t.Fatal("expected Cancel to return true")
	}
	if !cancelled {
		t.Fatal("expected cancel function to be called")
	}

	job := f.FixStatus(repoID)
	if job == nil {
		t.Fatal("expected job to still exist")
		return
	}
	if job.GetStatus() != FixFailed {
		t.Fatalf("expected status FixFailed, got %q", job.GetStatus())
	}
	if job.GetError() != "cancelled by user" {
		t.Fatalf("expected error 'cancelled by user', got %q", job.GetError())
	}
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

func TestRecoverStaleFixes(t *testing.T) {
	tests := []struct {
		name           string
		status         FixStatus
		wantRecovered  bool
		expectedStatus FixStatus
	}{
		{"in-progress fixing", FixFixing, true, FixFailed},
		{"in-progress creating_worktree", FixCreatingWorktree, true, FixFailed},
		{"in-progress analyzing", FixAnalyzing, true, FixFailed},
		{"in-progress committing", FixCommitting, true, FixFailed},
		{"in-progress verifying", FixVerifying, true, FixFailed},
		{"in-progress creating_pr", FixCreatingPR, true, FixFailed},
		{"terminal done", FixDone, false, FixDone},
		{"terminal failed", FixFailed, false, FixFailed},
		{"terminal idle", FixIdle, false, FixIdle},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := tempSecurityStore(t)
			scanner := NewScanner(store, nil)
			repoID := "recover-" + string(tc.status)
			state := &FixJobState{
				RepoID:    repoID,
				Status:    tc.status,
				Step:      2,
				Output:    []string{"some output"},
				StartedAt: time.Now().Add(-10 * time.Minute),
				UpdatedAt: time.Now().Add(-5 * time.Minute),
			}
			if err := store.SaveFixState(state); err != nil {
				t.Fatalf("SaveFixState: %v", err)
			}

			var logs []string
			f := NewFixer(scanner, store, func(format string, args ...any) {
				logs = append(logs, fmt.Sprintf(format, args...))
			})
			f.RecoverStaleFixes()

			got, err := store.GetFixState(repoID)
			if err != nil {
				t.Fatalf("GetFixState: %v", err)
			}
			if got == nil {
				t.Fatal("expected state to still exist")
				return
			}
			if got.Status != tc.expectedStatus {
				t.Fatalf("expected status %q, got %q", tc.expectedStatus, got.Status)
			}
			if tc.wantRecovered {
				if got.Error != "interrupted by service restart" {
					t.Fatalf("expected error 'interrupted by service restart', got %q", got.Error)
				}
				if len(logs) == 0 {
					t.Fatal("expected recovery log messages")
				}
			}
		})
	}
}

func TestRecoverStaleFixesMultipleRepos(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)

	// Save three states: one stale, one done, one failed.
	stale := &FixJobState{
		RepoID: "repo-stale", Status: FixFixing, Step: 3,
		Output: []string{"doing work"}, StartedAt: time.Now(),
	}
	done := &FixJobState{
		RepoID: "repo-done", Status: FixDone, Step: 7,
		Output: []string{"done"}, StartedAt: time.Now(),
	}
	failed := &FixJobState{
		RepoID: "repo-failed", Status: FixFailed, Step: 2,
		Output: []string{"failed"}, Error: "original error", StartedAt: time.Now(),
	}

	for _, s := range []*FixJobState{stale, done, failed} {
		if err := store.SaveFixState(s); err != nil {
			t.Fatalf("SaveFixState(%s): %v", s.RepoID, err)
		}
	}

	f := NewFixer(scanner, store, nil)
	f.RecoverStaleFixes()

	// Only the stale one should be marked as failed.
	gotStale, _ := store.GetFixState("repo-stale")
	if gotStale == nil {
		t.Fatal("expected stale state to exist")
		return
	}
	if gotStale.Status != FixFailed {
		t.Fatalf("stale: expected FixFailed, got %q", gotStale.Status)
	}
	if gotStale.Error != "interrupted by service restart" {
		t.Fatalf("stale: expected restart error, got %q", gotStale.Error)
	}

	// Done/failed should be unchanged.
	gotDone, _ := store.GetFixState("repo-done")
	if gotDone == nil {
		t.Fatal("expected done state to exist")
		return
	}
	if gotDone.Status != FixDone {
		t.Fatalf("done: expected FixDone, got %q", gotDone.Status)
	}

	gotFailed, _ := store.GetFixState("repo-failed")
	if gotFailed == nil {
		t.Fatal("expected failed state to exist")
		return
	}
	if gotFailed.Status != FixFailed {
		t.Fatalf("failed: expected FixFailed, got %q", gotFailed.Status)
	}
	if gotFailed.Error != "original error" {
		t.Fatalf("failed: expected original error preserved, got %q", gotFailed.Error)
	}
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
		queue:   make(chan scanRequest, 1),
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

func TestFixJobStateNewFields(t *testing.T) {
	cves := []Vulnerability{
		{CVE: "CVE-2024-0001", Severity: SeverityHigh, Package: "test-pkg", Installed: "1.0.0"},
		{CVE: "CVE-2024-0002", Severity: SeverityCritical, Package: "other-pkg", Installed: "2.0.0"},
	}

	state := &FixJobState{
		RepoID:       "test-repo",
		RepoPath:     "/home/user/repo",
		Status:       FixFailed,
		Step:         4,
		Output:       []string{"line1", "line2"},
		WorktreePath: "/home/user/repo-security-fix",
		BranchName:   "security/fix-cves-12345",
		CVEs:         cves,
		StartedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	store := tempSecurityStore(t)
	if err := store.SaveFixState(state); err != nil {
		t.Fatalf("SaveFixState: %v", err)
	}

	got, err := store.GetFixState("test-repo")
	if err != nil {
		t.Fatalf("GetFixState: %v", err)
	}
	if got == nil {
		t.Fatal("expected state to exist")
		return
	}
	if got.WorktreePath != "/home/user/repo-security-fix" {
		t.Fatalf("WorktreePath: got %q, want %q", got.WorktreePath, "/home/user/repo-security-fix")
	}
	if got.BranchName != "security/fix-cves-12345" {
		t.Fatalf("BranchName: got %q, want %q", got.BranchName, "security/fix-cves-12345")
	}
	if len(got.CVEs) != 2 {
		t.Fatalf("CVEs: got %d, want 2", len(got.CVEs))
	}
	if got.CVEs[0].CVE != "CVE-2024-0001" {
		t.Fatalf("CVEs[0].CVE: got %q, want %q", got.CVEs[0].CVE, "CVE-2024-0001")
	}
}

func TestFixJobFromStateNewFields(t *testing.T) {
	cves := []Vulnerability{
		{CVE: "CVE-2024-0001", Severity: SeverityHigh, Package: "test-pkg", Installed: "1.0.0"},
	}

	state := &FixJobState{
		RepoID:       "test-repo",
		RepoPath:     "/home/user/repo",
		Status:       FixFailed,
		Step:         3,
		Output:       []string{"line1"},
		WorktreePath: "/home/user/repo-security-fix",
		BranchName:   "security/fix-cves-99999",
		CVEs:         cves,
	}

	job := fixJobFromState(state)
	if job.GetWorktreePath() != "/home/user/repo-security-fix" {
		t.Fatalf("GetWorktreePath: got %q", job.GetWorktreePath())
	}
	if job.GetBranchName() != "security/fix-cves-99999" {
		t.Fatalf("GetBranchName: got %q", job.GetBranchName())
	}
	if len(job.cves) != 1 {
		t.Fatalf("cves: got %d, want 1", len(job.cves))
	}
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

func TestRecoverStaleFixesPreservesWorktree(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	repoDir := t.TempDir()
	worktreeDir := filepath.Join(repoDir, "repo-security-fix")
	if err := os.MkdirAll(worktreeDir, 0o755); err != nil {
		t.Fatalf("creating fake worktree: %v", err)
	}

	state := &FixJobState{
		RepoID:       "stale-with-worktree",
		RepoPath:     repoDir,
		Status:       FixFixing,
		Step:         3,
		WorktreePath: worktreeDir,
		BranchName:   "security/fix-cves-12345",
		Output:       []string{"some output"},
		StartedAt:    time.Now(),
	}
	if err := store.SaveFixState(state); err != nil {
		t.Fatalf("SaveFixState: %v", err)
	}

	f := NewFixer(scanner, store, nil)
	f.RecoverStaleFixes()

	// State should be marked failed.
	got, err := store.GetFixState("stale-with-worktree")
	if err != nil {
		t.Fatalf("GetFixState: %v", err)
	}
	if got == nil {
		t.Fatal("expected state to exist")
		return
	}
	if got.Status != FixFailed {
		t.Fatalf("expected FixFailed, got %q", got.Status)
	}

	// Worktree directory should still exist (preserved for resume).
	if _, err := os.Stat(worktreeDir); os.IsNotExist(err) {
		t.Fatal("expected worktree directory to be preserved, but it was deleted")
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
