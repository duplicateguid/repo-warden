package security

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/background"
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
	// Depending on whether the first has begun, the second joins it or is dropped.
	if !containsLogFormat(gotLogs, "scan already "+scanSkipped) && !containsLogFormat(gotLogs, "scan already "+scanJoined) {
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

const queuedRepo = "repo"

// newIdleScanner returns a scanner whose queue nothing takes from, so that it
// shows what was asked for.
func newIdleScanner() *Scanner {
	return &Scanner{
		running: map[string]*scanJob{}, log: func(string, ...any) {},
		work: background.NewGroup(), wake: make(chan struct{}, 1),
	}
}

// queuedScans returns the scans in the queue, in the order in which they run.
func queuedScans(s *Scanner) []scanRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	var requests []scanRequest
	for _, request := range slices.Concat(s.first, s.background) {
		requests = append(requests, *request)
	}
	return requests
}

// takeScan has the next scan of the queue begin, as the queue does.
func takeScan(t *testing.T, s *Scanner) scanRun {
	t.Helper()
	run, ok := s.take(t.Context())
	if !ok {
		t.Fatal("no scan is queued")
	}
	t.Cleanup(func() { run.cancel(nil) })
	return run
}

// TestScanAsyncJoinsAQueuedScan asks for a scan while a weaker or a stronger one
// waits in the queue: the one scan has to do what both ask for.
func TestScanAsyncJoinsAQueuedScan(t *testing.T) {
	afterSync := ScanOptions{Rebuild: true, Repeat: true, HasGolem: true}
	tests := []struct {
		name          string
		first, second ScanOptions
		want          ScanOptions
	}{
		{name: "sync after a first scan", second: afterSync, want: afterSync},
		{name: "retry after a sync", first: afterSync, second: ScanOptions{HasGolem: true}, want: afterSync},
		{name: "no longer a golem repository", first: ScanOptions{HasGolem: true}, second: ScanOptions{}, want: ScanOptions{}},
		{name: "neither builds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newIdleScanner()
			s.ScanAsync(queuedRepo, "/repo", "main", tt.first)
			s.ScanAsync(queuedRepo, "/repo", "feature", tt.second)

			want := scanRequest{repoID: queuedRepo, repoPath: "/repo", branch: "feature", opts: tt.want}
			if got := queuedScans(s); len(got) != 1 || got[0] != want {
				t.Errorf("queue = %+v, want only %+v", got, want)
			}
		})
	}
}

// TestScanAsyncRepeat asks for a scan of a repository while another scan of it
// waits in the queue, or runs. One that runs can have missed a change, and one
// that is queued has to build again for it.
func TestScanAsyncRepeat(t *testing.T) {
	tests := []struct {
		name   string
		begun  bool
		repeat bool
		again  bool
		// wantRebuild is of the last scan.
		wantRebuild bool
	}{
		{name: "running, repeat", begun: true, repeat: true, again: true, wantRebuild: true},
		{name: "running, no repeat", begun: true},
		{name: "queued, repeat", repeat: true, wantRebuild: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newIdleScanner()
			s.ScanAsync(queuedRepo, "/repo", "main", ScanOptions{})
			var last scanRequest
			if tt.begun {
				last = takeScan(t, s).request
			}

			for range 2 {
				s.ScanAsync(queuedRepo, "/repo", "main", ScanOptions{Rebuild: true, Repeat: tt.repeat})
			}
			if tt.begun && len(queuedScans(s)) != 0 {
				t.Fatal("queued before the scan ended")
			}
			if !tt.begun {
				last = takeScan(t, s).request
			}
			s.removeJob(queuedRepo)

			after := queuedScans(s)
			if (len(after) == 1) != tt.again || len(after) > 1 {
				t.Fatalf("scans queued after it = %+v, want one: %v", after, tt.again)
			}
			if tt.again {
				last = after[0]
			}
			if last.repoID != queuedRepo || last.opts.Rebuild != tt.wantRebuild {
				t.Errorf("last scan = %+v, want rebuild %v", last, tt.wantRebuild)
			}
		})
	}
}

// TestWeakerScanDoesNotReplaceTheNext asks for a weaker scan at each moment at
// which the one that a sync asked for still has to come.
func TestWeakerScanDoesNotReplaceTheNext(t *testing.T) {
	for _, when := range []string{"before the scan ends", "right after it ended"} {
		t.Run(when, func(t *testing.T) {
			s := newIdleScanner()
			s.ensureJob(queuedRepo)
			s.ScanAsync(queuedRepo, "/repo", "main", ScanOptions{Rebuild: true, Repeat: true})
			weaker := func() { s.ScanAsync(queuedRepo, "/repo", "main", ScanOptions{}) }
			if when == "before the scan ends" {
				weaker()
				s.removeJob(queuedRepo)
			} else {
				// The place is taken over at once.
				s.removeJob(queuedRepo)
				if got := s.Status(queuedRepo); got != StatusBuilding {
					t.Errorf("Status() = %s, want the next scan waiting", got)
				}
				weaker()
			}

			if got := queuedScans(s); len(got) != 1 || !got[0].opts.Rebuild {
				t.Errorf("queue = %+v, want one scan that builds", got)
			}
		})
	}
}

// TestNoRepeatAfterStop has the scanner stopped during a scan that another was to
// follow.
func TestNoRepeatAfterStop(t *testing.T) {
	s := newIdleScanner()
	s.ensureJob(queuedRepo)
	s.ScanAsync(queuedRepo, "/repo", "main", ScanOptions{Repeat: true})
	ended := s.Stop()
	s.removeJob(queuedRepo)
	<-ended
	if queued := queuedScans(s); len(queued) != 0 || len(s.running) != 0 {
		t.Errorf("%d scans queued and %d jobs after Stop, want none", len(queued), len(s.running))
	}
}

// TestNothingIsTakenOnceStopped covers a scan that was queued just before the
// scanner was stopped.
func TestNothingIsTakenOnceStopped(t *testing.T) {
	s := newIdleScanner()
	s.ScanAsync(queuedRepo, "/repo", "main", ScanOptions{})
	s.work.Stop(errRestarting)
	if run, ok := s.take(s.work.Context()); ok {
		t.Errorf("took %+v, want nothing", run.request)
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
