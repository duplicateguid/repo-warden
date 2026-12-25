package security

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestScannerScanAsyncQueuesAndSkipsDuplicate(t *testing.T) {
	logPath := installFakeBash(t)
	t.Setenv("ARCANUM_FAKE_SCAN_SLEEP", "0.2")
	store := tempSecurityStore(t)
	logs := make([]string, 0, 2)
	var logsMu sync.Mutex
	scanner := NewScanner(store, func(format string, args ...any) {
		logsMu.Lock()
		logs = append(logs, format)
		logsMu.Unlock()
	})
	repoPath := t.TempDir()
	repoID := "async-repo"

	scanner.ScanAsync(repoID, repoPath, "main", ScanOptions{})
	scanner.ScanAsync(repoID, filepath.Join(t.TempDir(), "other"), "feature", ScanOptions{})

	if got := scanner.Status(repoID); got != StatusBuilding && got != StatusScanning {
		t.Fatalf("Status() = %q, want running status", got)
	}
	logsMu.Lock()
	gotLogs := append([]string(nil), logs...)
	logsMu.Unlock()
	if !containsLogFormat(gotLogs, "scan already running for %s, skipping") {
		t.Fatalf("expected duplicate scan log, got %v", gotLogs)
	}

	waitForScanCompletion(t, scanner, repoID)
	contents, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(contents), "gol validate security"); got != 1 {
		t.Fatalf("scan command count = %d, want 1\n%s", got, contents)
	}
}

func containsLogFormat(logs []string, want string) bool {
	for _, got := range logs {
		if got == want {
			return true
		}
	}
	return false
}

func waitForScanCompletion(t *testing.T, scanner *Scanner, repoID string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		scanner.mu.Lock()
		_, running := scanner.running[repoID]
		scanner.mu.Unlock()
		if !running {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("scan did not complete")
}
