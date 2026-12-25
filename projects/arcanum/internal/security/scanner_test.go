package security

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewScanner(t *testing.T) {
	store := tempSecurityStore(t)

	t.Run("with logger", func(t *testing.T) {
		called := false
		s := NewScanner(store, func(string, ...any) { called = true })
		if s == nil {
			t.Fatal("expected non-nil scanner")
		}
		s.log("test")
		if !called {
			t.Fatal("expected log function to be called")
		}
	})

	t.Run("nil logger uses no-op", func(t *testing.T) {
		s := NewScanner(store, nil)
		if s == nil {
			t.Fatal("expected non-nil scanner")
		}
		// Should not panic.
		s.log("test %s %d", "hello", 42)
	})
}

func TestScannerStatusIdle(t *testing.T) {
	store := tempSecurityStore(t)
	s := NewScanner(store, nil)

	status := s.Status("no-such-repo")
	if status != StatusIdle {
		t.Fatalf("expected %q, got %q", StatusIdle, status)
	}
}

func TestScannerStatusFromStore(t *testing.T) {
	store := tempSecurityStore(t)
	s := NewScanner(store, nil)

	tests := []struct {
		name        string
		storeStatus ScanStatus
		want        ScanStatus
	}{
		{"complete", StatusComplete, StatusComplete},
		{"failed", StatusFailed, StatusFailed},
		{"scanning", StatusScanning, StatusScanning},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoID := "status-test-" + tc.name
			result := makeScanResult(repoID, 1)
			result.Status = tc.storeStatus

			if err := store.Save(result); err != nil {
				t.Fatalf("Save error: %v", err)
			}

			got := s.Status(repoID)
			if got != tc.want {
				t.Fatalf("Status: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScannerStatusRunningJob(t *testing.T) {
	store := tempSecurityStore(t)
	s := NewScanner(store, nil)
	repoID := "running-repo"

	// Inject a running job directly.
	s.mu.Lock()
	s.running[repoID] = &scanJob{status: StatusBuilding}
	s.mu.Unlock()

	got := s.Status(repoID)
	if got != StatusBuilding {
		t.Fatalf("expected %q for running job, got %q", StatusBuilding, got)
	}
}

func TestScannerCancelNoOp(t *testing.T) {
	store := tempSecurityStore(t)
	s := NewScanner(store, nil)

	// Should not panic when cancelling a non-existent job.
	s.Cancel("non-existent-repo")
}

func TestScannerCancelRunningJob(t *testing.T) {
	store := tempSecurityStore(t)
	s := NewScanner(store, nil)
	repoID := "cancel-repo"
	cancelled := false

	s.mu.Lock()
	s.running[repoID] = &scanJob{
		status: StatusScanning,
		cancel: func() { cancelled = true },
	}
	s.mu.Unlock()

	s.Cancel(repoID)
	if !cancelled {
		t.Fatal("expected cancel function to be called")
	}
}

func TestScannerSetJobStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		seedJob    bool
		status     ScanStatus
		wantStatus ScanStatus
	}{
		{name: "updates existing job", seedJob: true, status: StatusScanning, wantStatus: StatusScanning},
		{name: "ignores missing job", seedJob: false, status: StatusFailed},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := NewScanner(tempSecurityStore(t), nil)
			repoID := "repo-" + tc.name
			if tc.seedJob {
				s.mu.Lock()
				s.running[repoID] = &scanJob{status: StatusBuilding}
				s.mu.Unlock()
			}

			s.setJobStatus(repoID, tc.status)

			s.mu.Lock()
			job := s.running[repoID]
			s.mu.Unlock()
			if !tc.seedJob {
				if job != nil {
					t.Fatalf("expected no job, got %+v", job)
				}
				return
			}
			if job == nil {
				t.Fatal("expected job")
			}
			if job.status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", job.status, tc.wantStatus)
			}
		})
	}
}

func TestScannerParseAndSaveHelpers(t *testing.T) {
	t.Parallel()
	grypeOut := "NAME       INSTALLED  FIXED-IN  TYPE       VULNERABILITY   SEVERITY\n" +
		"openssl    1.0.0      1.0.1     deb        CVE-2024-0001  High\n"
	tests := []struct {
		name       string
		scanOut    string
		scanErr    error
		wantStatus ScanStatus
		wantVulns  int
	}{
		{name: "successful stdout parse", scanOut: grypeOut, wantStatus: StatusComplete, wantVulns: 1},
		{name: "scan error with vulnerabilities is complete", scanOut: grypeOut, scanErr: fmt.Errorf("scanner exited"), wantStatus: StatusComplete, wantVulns: 1},
		{name: "scan error without vulnerabilities is failed", scanOut: "", scanErr: fmt.Errorf("scanner exited"), wantStatus: StatusFailed, wantVulns: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := tempSecurityStore(t)
			s := NewScanner(store, nil)
			repoPath := t.TempDir()
			got, err := s.buildAndSaveResult("repo-"+tc.name, repoPath, "main", time.Now().Add(-time.Second),
				scanOutcome{stdout: tc.scanOut, err: tc.scanErr, sarifTrusted: true})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil {
				t.Fatal("expected result")
			}
			if got.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", got.Status, tc.wantStatus)
			}
			if len(got.Vulnerabilities) != tc.wantVulns {
				t.Fatalf("vulnerabilities = %d, want %d", len(got.Vulnerabilities), tc.wantVulns)
			}
			if tc.scanErr != nil && got.Error == "" {
				t.Fatal("expected scan error to be recorded")
			}
		})
	}
}

func TestScannerParseResultsFallsBackFromBadSARIF(t *testing.T) {
	t.Parallel()
	repoPath := t.TempDir()
	sarifDir := filepath.Join(repoPath, "artifacts", "sarif", securityName)
	if err := os.MkdirAll(sarifDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sarifDir, "bad.sarif"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout := "NAME       INSTALLED  FIXED-IN  TYPE       VULNERABILITY   SEVERITY\n" +
		"openssl    1.0.0      1.0.1     deb        CVE-2024-0001  High\n"
	got, err := NewScanner(tempSecurityStore(t), nil).parseResults(repoPath, stdout, true)
	if err != nil {
		t.Fatalf("parseResults() error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("vulnerabilities = %d, want 1", len(got))
	}
}

func TestScannerBuildAndSaveResultSaveError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	notDir := filepath.Join(dir, "not-dir")
	if err := os.WriteFile(notDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStoreWithDir(filepath.Join(notDir, "security"))
	s := NewScanner(store, nil)
	got, err := s.buildAndSaveResult("repo", t.TempDir(), "main", time.Now(), scanOutcome{sarifTrusted: true})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if got == nil {
		t.Fatal("expected result despite save error")
	}
}

func TestScannerSaveFailedResultSaveError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	notDir := filepath.Join(dir, "not-dir")
	if err := os.WriteFile(notDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStoreWithDir(filepath.Join(notDir, "security"))
	s := NewScanner(store, nil)
	got, err := s.saveFailedResult("repo", t.TempDir(), "main", time.Now(), "boom")
	if err == nil {
		t.Fatal("expected scan failed error, got nil")
	}
	if got == nil || got.Status != StatusFailed {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestRunCommand(t *testing.T) {
	tests := []struct {
		name    string
		cmd     string
		wantErr bool
		wantOut string
	}{
		{
			name:    "simple echo",
			cmd:     "echo hello",
			wantErr: false,
			wantOut: "hello",
		},
		{
			name:    "failing command",
			cmd:     "exit 1",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			out, err := runCommand(t.Context(), dir, tc.cmd, 10*1e9)
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantOut != "" && out != tc.wantOut {
				t.Fatalf("output: got %q, want %q", out, tc.wantOut)
			}
		})
	}
}

func TestContainsErrorPattern(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   bool
	}{
		{"clean output", "NAME INSTALLED FIXED-IN TYPE VULNERABILITY SEVERITY", false},
		{"empty", "", false},
		{"docker error", "docker: Error response from daemon: pull access denied", true},
		{"scan failed", "Error: security scan failed: grype exited with error", true},
		{"no route", "dial tcp 1.2.3.4:443: connect: no route to host", true},
		{"connection refused", "dial tcp 127.0.0.1:2375: connect: connection refused", true},
		{"permission denied", "Got permission denied while trying to connect to the Docker daemon", true},
		{"command not found", "bash: gol: command not found", true},
		{"case insensitive", "ERROR: Security Scan Failed: grype", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := containsErrorPattern(tc.output)
			if got != tc.want {
				t.Errorf("containsErrorPattern(%q) = %v, want %v", tc.output[:min(len(tc.output), 50)], got, tc.want)
			}
		})
	}
}

func TestRunScanPanicRecovery(t *testing.T) {
	store := tempSecurityStore(t)
	var logged string
	s := NewScanner(store, func(format string, args ...any) {
		logged += fmt.Sprintf(format, args...)
	})

	repoID := "panic-repo"
	repoPath := t.TempDir()

	// Set running map to nil to force an immediate panic in ensureJob
	// (writing to a nil map panics in Go). This avoids running real
	// external commands during the test.
	s.running = nil

	s.runScan(scanRequest{
		repoID:   repoID,
		repoPath: repoPath,
		branch:   "main",
	})

	if !strings.Contains(logged, "PANIC") {
		t.Errorf("expected PANIC in log, got: %q", logged)
	}
}

func TestProcessQueueSurvivesPanic(t *testing.T) {
	var logs []string
	s := &Scanner{
		store:   tempSecurityStore(t),
		running: nil, // nil map forces immediate panic in ensureJob
		log: func(format string, args ...any) {
			logs = append(logs, fmt.Sprintf(format, args...))
		},
		queue: make(chan scanRequest, 10),
	}

	// Enqueue two requests — both will panic due to nil running map.
	s.queue <- scanRequest{repoID: "repo-1", repoPath: t.TempDir(), branch: "main"}
	s.queue <- scanRequest{repoID: "repo-2", repoPath: t.TempDir(), branch: "main"}
	close(s.queue)

	// processQueue should recover from both panics and drain the queue.
	s.processQueue()

	// Both panics should have been logged.
	panicCount := 0
	for _, l := range logs {
		if strings.Contains(l, "PANIC") {
			panicCount++
		}
	}
	if panicCount != 2 {
		t.Errorf("expected 2 PANIC log entries, got %d", panicCount)
	}
}
