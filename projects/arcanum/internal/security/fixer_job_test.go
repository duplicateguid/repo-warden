package security

import (
	"strings"
	"testing"
	"time"
)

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
		{name: "clearing", status: FixClearing, want: "Clearing the last fix"},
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
