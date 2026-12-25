package security

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func tempSecurityStore(t *testing.T) *Store {
	t.Helper()
	return NewStoreWithDir(t.TempDir())
}

func TestNewStore(t *testing.T) {
	t.Parallel()
	store := NewStore()
	if store == nil {
		t.Fatal("expected store")
	}
	if store.dir == "" {
		t.Fatal("expected default store directory")
	}
	if filepath.Base(store.dir) != securityName {
		t.Fatalf("store dir base = %q, want %q", filepath.Base(store.dir), securityName)
	}
}

func makeScanResult(repoID string, vulns int) *ScanResult {
	severities := []Severity{SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow, SeverityNegligible}
	vs := make([]Vulnerability, vulns)
	for i := range vs {
		vs[i] = Vulnerability{
			Package:   "pkg-" + string(rune('a'+i%26)),
			Installed: "1.0.0",
			FixedIn:   "2.0.0",
			Type:      "go-module",
			CVE:       "CVE-2024-" + string(rune('0'+i%10)) + string(rune('0'+i%10)),
			Severity:  severities[i%len(severities)],
		}
	}

	r := &ScanResult{
		RepoID:          repoID,
		RepoPath:        "/home/user/" + repoID,
		Branch:          "main",
		ScannedAt:       time.Now(),
		Duration:        "5.2s",
		Vulnerabilities: vs,
		RawOutput:       "raw grype output",
		Status:          StatusComplete,
	}
	r.ComputeSummary()
	return r
}

func TestGetNonexistent(t *testing.T) {
	s := tempSecurityStore(t)
	result, err := s.Get("nonexistent")
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if result != nil {
		t.Fatal("expected nil result for nonexistent repo")
	}
}

func TestSaveAndGet(t *testing.T) {
	s := tempSecurityStore(t)
	want := makeScanResult("test-repo", 5)

	if err := s.Save(want); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	got, err := s.Get("test-repo")
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if got == nil {
		t.Fatal("expected non-nil result after save")
	}
	if got.RepoID != want.RepoID {
		t.Fatalf("RepoID: got %q, want %q", got.RepoID, want.RepoID)
	}
	if got.RepoPath != want.RepoPath {
		t.Fatalf("RepoPath: got %q, want %q", got.RepoPath, want.RepoPath)
	}
	if got.Branch != want.Branch {
		t.Fatalf("Branch: got %q, want %q", got.Branch, want.Branch)
	}
	if got.Status != want.Status {
		t.Fatalf("Status: got %q, want %q", got.Status, want.Status)
	}
	if len(got.Vulnerabilities) != len(want.Vulnerabilities) {
		t.Fatalf("Vulnerabilities: got %d, want %d", len(got.Vulnerabilities), len(want.Vulnerabilities))
	}
	if got.Summary.Total != want.Summary.Total {
		t.Fatalf("Summary.Total: got %d, want %d", got.Summary.Total, want.Summary.Total)
	}
}

func TestSaveOverwrite(t *testing.T) {
	s := tempSecurityStore(t)
	repoID := "overwrite-test"

	first := makeScanResult(repoID, 3)
	if err := s.Save(first); err != nil {
		t.Fatalf("Save first error: %v", err)
	}

	second := makeScanResult(repoID, 7)
	if err := s.Save(second); err != nil {
		t.Fatalf("Save second error: %v", err)
	}

	got, err := s.Get(repoID)
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if got == nil {
		t.Fatal("expected non-nil result after overwrite")
	}
	if len(got.Vulnerabilities) != 7 {
		t.Fatalf("expected 7 vulnerabilities after overwrite, got %d", len(got.Vulnerabilities))
	}
}

func TestDeleteStore(t *testing.T) {
	s := tempSecurityStore(t)
	repoID := "delete-test"

	if err := s.Save(makeScanResult(repoID, 2)); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	if err := s.Delete(repoID); err != nil {
		t.Fatalf("Delete error: %v", err)
	}

	got, err := s.Get(repoID)
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if got != nil {
		t.Fatal("expected nil result after delete")
	}
}

func TestDeleteNonexistent(t *testing.T) {
	s := tempSecurityStore(t)
	if err := s.Delete("does-not-exist"); err != nil {
		t.Fatalf("Delete nonexistent should not error, got: %v", err)
	}
}

func TestGetSummary(t *testing.T) {
	s := tempSecurityStore(t)
	repoID := "summary-test"

	original := makeScanResult(repoID, 10)
	if err := s.Save(original); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	summary, status, err := s.GetSummary(repoID)
	if err != nil {
		t.Fatalf("GetSummary error: %v", err)
	}
	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
	if status == nil {
		t.Fatal("expected non-nil status")
	}
	if *status != StatusComplete {
		t.Fatalf("expected status %q, got %q", StatusComplete, *status)
	}
	if summary.Total != 10 {
		t.Fatalf("expected total 10, got %d", summary.Total)
	}
	if summary.Critical != original.Summary.Critical {
		t.Fatalf("Critical: got %d, want %d", summary.Critical, original.Summary.Critical)
	}
	if summary.High != original.Summary.High {
		t.Fatalf("High: got %d, want %d", summary.High, original.Summary.High)
	}
}

func TestGetSummaryNonexistent(t *testing.T) {
	s := tempSecurityStore(t)
	summary, status, err := s.GetSummary("nonexistent")
	if err != nil {
		t.Fatalf("GetSummary error: %v", err)
	}
	if summary != nil {
		t.Fatal("expected nil summary for nonexistent repo")
	}
	if status != nil {
		t.Fatal("expected nil status for nonexistent repo")
	}
}

func TestAtomicWriteStore(t *testing.T) {
	s := tempSecurityStore(t)
	repoID := "atomic-test"

	if err := s.Save(makeScanResult(repoID, 3)); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	matches, _ := filepath.Glob(filepath.Join(s.dir, "*.tmp"))
	if len(matches) > 0 {
		t.Fatalf("expected no .tmp files, found: %v", matches)
	}
}

func TestConcurrentAccess(t *testing.T) {
	s := tempSecurityStore(t)
	repoID := "concurrent-test"

	var wg sync.WaitGroup
	errs := make(chan error, 10)

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			r := makeScanResult(repoID, n+1)
			if err := s.Save(r); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent Save error: %v", err)
	}

	got, err := s.Get(repoID)
	if err != nil {
		t.Fatalf("Get after concurrent writes error: %v", err)
	}
	if got == nil {
		t.Fatal("expected non-nil result after concurrent writes")
	}
}

func makeFixJobState(repoID string) *FixJobState {
	return &FixJobState{
		RepoID:    repoID,
		Status:    FixDone,
		Step:      5,
		Output:    []string{"line1", "line2", "✅ Fix complete"},
		PRURL:     "https://github.com/org/repo/pull/42",
		StartedAt: time.Now().Add(-5 * time.Minute),
		UpdatedAt: time.Now(),
	}
}

func TestSaveAndGetFixState(t *testing.T) {
	s := tempSecurityStore(t)
	want := makeFixJobState("fix-test")

	if err := s.SaveFixState(want); err != nil {
		t.Fatalf("SaveFixState error: %v", err)
	}

	got, err := s.GetFixState("fix-test")
	if err != nil {
		t.Fatalf("GetFixState error: %v", err)
	}
	if got == nil {
		t.Fatal("expected non-nil fix state after save")
	}
	if got.RepoID != want.RepoID {
		t.Fatalf("RepoID: got %q, want %q", got.RepoID, want.RepoID)
	}
	if got.Status != want.Status {
		t.Fatalf("Status: got %q, want %q", got.Status, want.Status)
	}
	if got.Step != want.Step {
		t.Fatalf("Step: got %d, want %d", got.Step, want.Step)
	}
	if len(got.Output) != len(want.Output) {
		t.Fatalf("Output length: got %d, want %d", len(got.Output), len(want.Output))
	}
	if got.PRURL != want.PRURL {
		t.Fatalf("PRURL: got %q, want %q", got.PRURL, want.PRURL)
	}
}

func TestGetFixStateNonexistent(t *testing.T) {
	s := tempSecurityStore(t)
	got, err := s.GetFixState("nonexistent")
	if err != nil {
		t.Fatalf("GetFixState error: %v", err)
	}
	if got != nil {
		t.Fatal("expected nil fix state for nonexistent repo")
	}
}

func TestSaveFixStateOverwrite(t *testing.T) {
	s := tempSecurityStore(t)
	repoID := "fix-overwrite"

	first := makeFixJobState(repoID)
	first.Status = FixFixing
	if err := s.SaveFixState(first); err != nil {
		t.Fatalf("SaveFixState first error: %v", err)
	}

	second := makeFixJobState(repoID)
	second.Status = FixDone
	second.PRURL = "https://github.com/org/repo/pull/99"
	if err := s.SaveFixState(second); err != nil {
		t.Fatalf("SaveFixState second error: %v", err)
	}

	got, err := s.GetFixState(repoID)
	if err != nil {
		t.Fatalf("GetFixState error: %v", err)
	}
	if got == nil {
		t.Fatal("expected non-nil fix state after overwrite")
	}
	if got.Status != FixDone {
		t.Fatalf("Status: got %q, want %q", got.Status, FixDone)
	}
	if got.PRURL != "https://github.com/org/repo/pull/99" {
		t.Fatalf("PRURL: got %q, want updated value", got.PRURL)
	}
}

func TestDeleteFixState(t *testing.T) {
	s := tempSecurityStore(t)
	repoID := "fix-delete"

	if err := s.SaveFixState(makeFixJobState(repoID)); err != nil {
		t.Fatalf("SaveFixState error: %v", err)
	}

	if err := s.DeleteFixState(repoID); err != nil {
		t.Fatalf("DeleteFixState error: %v", err)
	}

	got, err := s.GetFixState(repoID)
	if err != nil {
		t.Fatalf("GetFixState error: %v", err)
	}
	if got != nil {
		t.Fatal("expected nil fix state after delete")
	}
}

func TestDeleteFixStateNonexistent(t *testing.T) {
	s := tempSecurityStore(t)
	if err := s.DeleteFixState("does-not-exist"); err != nil {
		t.Fatalf("DeleteFixState nonexistent should not error, got: %v", err)
	}
}

func TestFixStateAtomicWrite(t *testing.T) {
	s := tempSecurityStore(t)
	repoID := "fix-atomic"

	if err := s.SaveFixState(makeFixJobState(repoID)); err != nil {
		t.Fatalf("SaveFixState error: %v", err)
	}

	matches, _ := filepath.Glob(filepath.Join(s.dir, "*.tmp"))
	if len(matches) > 0 {
		t.Fatalf("expected no .tmp files, found: %v", matches)
	}
}

func TestFixStateWithError(t *testing.T) {
	s := tempSecurityStore(t)
	state := &FixJobState{
		RepoID:    "fix-error",
		Status:    FixFailed,
		Step:      3,
		Output:    []string{"step1", "step2", "❌ Failed at step 3: some error"},
		Error:     "some error",
		StartedAt: time.Now().Add(-2 * time.Minute),
		UpdatedAt: time.Now(),
	}

	if err := s.SaveFixState(state); err != nil {
		t.Fatalf("SaveFixState error: %v", err)
	}

	got, err := s.GetFixState("fix-error")
	if err != nil {
		t.Fatalf("GetFixState error: %v", err)
	}
	if got == nil {
		t.Fatal("expected non-nil fix state")
	}
	if got.Error != "some error" {
		t.Fatalf("Error: got %q, want %q", got.Error, "some error")
	}
	if got.Status != FixFailed {
		t.Fatalf("Status: got %q, want %q", got.Status, FixFailed)
	}
}

func TestFixStateDoesNotAffectScanResult(t *testing.T) {
	s := tempSecurityStore(t)
	repoID := "coexist-test"

	scanResult := makeScanResult(repoID, 3)
	if err := s.Save(scanResult); err != nil {
		t.Fatalf("Save scan result error: %v", err)
	}

	fixState := makeFixJobState(repoID)
	if err := s.SaveFixState(fixState); err != nil {
		t.Fatalf("SaveFixState error: %v", err)
	}

	// Both should coexist independently.
	gotScan, err := s.Get(repoID)
	if err != nil {
		t.Fatalf("Get scan error: %v", err)
	}
	if gotScan == nil {
		t.Fatal("expected scan result to still exist")
	}

	gotFix, err := s.GetFixState(repoID)
	if err != nil {
		t.Fatalf("GetFixState error: %v", err)
	}
	if gotFix == nil {
		t.Fatal("expected fix state to still exist")
	}

	// Deleting fix state should not affect scan result.
	if err := s.DeleteFixState(repoID); err != nil {
		t.Fatalf("DeleteFixState error: %v", err)
	}
	gotScan2, err := s.Get(repoID)
	if err != nil {
		t.Fatalf("Get scan error: %v", err)
	}
	if gotScan2 == nil {
		t.Fatal("scan result should survive fix state deletion")
	}
}

func TestListFixStatesEmpty(t *testing.T) {
	s := tempSecurityStore(t)
	states, err := s.ListFixStates()
	if err != nil {
		t.Fatalf("ListFixStates error: %v", err)
	}
	if len(states) != 0 {
		t.Fatalf("expected 0 states, got %d", len(states))
	}
}

func TestListFixStatesMultiple(t *testing.T) {
	s := tempSecurityStore(t)

	tests := []struct {
		repoID string
		status FixStatus
	}{
		{"repo-a", FixDone},
		{"repo-b", FixFixing},
		{"repo-c", FixFailed},
	}

	for _, tc := range tests {
		state := &FixJobState{
			RepoID:    tc.repoID,
			Status:    tc.status,
			Step:      3,
			Output:    []string{"output"},
			StartedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		if err := s.SaveFixState(state); err != nil {
			t.Fatalf("SaveFixState(%s): %v", tc.repoID, err)
		}
	}

	states, err := s.ListFixStates()
	if err != nil {
		t.Fatalf("ListFixStates error: %v", err)
	}
	if len(states) != 3 {
		t.Fatalf("expected 3 states, got %d", len(states))
	}

	// Verify all states were returned (order may vary).
	found := make(map[string]FixStatus)
	for _, st := range states {
		found[st.RepoID] = st.Status
	}
	for _, tc := range tests {
		status, ok := found[tc.repoID]
		if !ok {
			t.Fatalf("missing state for %s", tc.repoID)
		}
		if status != tc.status {
			t.Fatalf("status for %s: got %q, want %q", tc.repoID, status, tc.status)
		}
	}
}

func TestListFixStatesIgnoresNonFixFiles(t *testing.T) {
	s := tempSecurityStore(t)

	// Save a scan result (not a fix state).
	scanResult := makeScanResult("scan-repo", 3)
	if err := s.Save(scanResult); err != nil {
		t.Fatalf("Save scan result error: %v", err)
	}

	// Save one fix state.
	fix := &FixJobState{
		RepoID:    "fix-repo",
		Status:    FixDone,
		Step:      5,
		Output:    []string{"done"},
		StartedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := s.SaveFixState(fix); err != nil {
		t.Fatalf("SaveFixState error: %v", err)
	}

	states, err := s.ListFixStates()
	if err != nil {
		t.Fatalf("ListFixStates error: %v", err)
	}
	if len(states) != 1 {
		t.Fatalf("expected 1 fix state (ignoring scan results), got %d", len(states))
	}
	if states[0].RepoID != "fix-repo" {
		t.Fatalf("expected fix-repo, got %s", states[0].RepoID)
	}
}
