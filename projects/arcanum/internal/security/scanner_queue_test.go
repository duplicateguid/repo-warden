package security

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/notification"
)

func requireClosed(t *testing.T, ended <-chan struct{}) {
	t.Helper()
	select {
	case <-ended:
	case <-time.After(boundBudget):
		t.Fatalf("still open after %s", boundBudget)
	}
}

func requireOpen(t *testing.T, ended <-chan struct{}) {
	t.Helper()
	select {
	case <-ended:
		t.Fatal("closed with a scan still to come")
	default:
	}
}

// queuedIDs returns the repositories in the queue, in the order in which they run.
func queuedIDs(s *Scanner) string {
	var ids []string
	for _, request := range queuedScans(s) {
		ids = append(ids, request.repoID)
	}
	return strings.Join(ids, " ")
}

// TestScanQueueLanes asks for scans of both kinds while nothing runs.
func TestScanQueueLanes(t *testing.T) {
	background := ScanOptions{Background: true}
	type ask struct {
		repo string
		opts ScanOptions
	}
	tests := []struct {
		name string
		asks []ask
		want string
		// wantOpts is of the scan of repository "a".
		wantOpts ScanOptions
	}{
		{name: "background scans keep their order", asks: []ask{{"a", background}, {"b", background}},
			want: "a b", wantOpts: background},
		{name: "others go first", asks: []ask{{"a", background}, {"b", ScanOptions{}}, {"c", background}, {"d", ScanOptions{}}},
			want: "b d a c", wantOpts: background},
		{name: "a waiting background scan is asked for", asks: []ask{{"b", ScanOptions{}}, {"a", background}, {"c", background}, {"a", ScanOptions{Rebuild: true}}},
			want: "b a c", wantOpts: ScanOptions{Rebuild: true}},
		{name: "a waiting scan is asked for in the background", asks: []ask{{"a", ScanOptions{Rebuild: true}}, {"b", ScanOptions{}}, {"a", background}},
			want: "a b", wantOpts: ScanOptions{Rebuild: true}},
		{name: "asked for twice in the background", asks: []ask{{"a", background}, {"b", background}, {"a", background}},
			want: "a b", wantOpts: background},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newIdleScanner()
			for _, one := range tt.asks {
				s.ScanAsync(one.repo, "/repo", "main", one.opts)
			}
			if got := queuedIDs(s); got != tt.want {
				t.Errorf("queue = %q, want %q", got, tt.want)
			}
			for _, request := range queuedScans(s) {
				if request.repoID == "a" && request.opts != tt.wantOpts {
					t.Errorf("options = %+v, want %+v", request.opts, tt.wantOpts)
				}
			}
		})
	}
}

// TestPreemptedScanGoesToTheEndOfItsLane stops a background scan that has two
// more waiting behind it.
func TestPreemptedScanGoesToTheEndOfItsLane(t *testing.T) {
	s := newIdleScanner()
	s.store = tempSecurityStore(t)
	ended := s.ScanBackground("a", "/repo", "main", ScanOptions{})
	s.ScanBackground("b", "/repo", "main", ScanOptions{})
	run := takeScan(t, s)

	s.ScanAsync("c", "/repo", "main", ScanOptions{})
	if context.Cause(run.ctx) != errPreempted {
		t.Fatalf("cause = %v, want %v", context.Cause(run.ctx), errPreempted)
	}
	if result, err := s.saveFailedResult("a", "/repo", "main", time.Now(), "scan cancelled", ""); result != nil || err != errPreempted {
		t.Errorf("saveFailedResult() = %+v, %v, want nothing saved", result, err)
	}
	s.removeJob("a")

	if got := queuedIDs(s); got != "c b a" {
		t.Errorf("queue = %q, want %q", got, "c b a")
	}
	if got := s.Status("a"); got != StatusBuilding {
		t.Errorf("Status() = %q, want %q", got, StatusBuilding)
	}
	requireOpen(t, ended)
	if stored, err := s.store.Get("a"); stored != nil || err != nil {
		t.Errorf("stored = %+v, %v, want nothing", stored, err)
	}
}

// A scan that ends with its result before it heeds the stop has done its work.
func TestPreemptedScanThatFinishedIsNotRepeated(t *testing.T) {
	s := newIdleScanner()
	ended := s.ScanBackground("a", "/repo", "main", ScanOptions{})
	takeScan(t, s)
	s.ScanAsync("b", "/repo", "main", ScanOptions{})

	s.removeJob("a")

	if got := queuedIDs(s); got != "b" {
		t.Errorf("queue = %q, want %q", got, "b")
	}
	requireClosed(t, ended)
}

// TestAskedForWhileRunningInTheBackground asks for a scan of the repository that
// a background scan is at.
func TestAskedForWhileRunningInTheBackground(t *testing.T) {
	s := newIdleScanner()
	ended := s.ScanBackground(queuedRepo, "/repo", "main", ScanOptions{})
	s.ScanBackground("other", "/repo", "main", ScanOptions{})
	run := takeScan(t, s)

	s.ScanAsync(queuedRepo, "/repo", "feature", ScanOptions{})
	s.ScanAsync(queuedRepo, "/repo", "feature", ScanOptions{Rebuild: true})
	if context.Cause(run.ctx) != errPreempted {
		t.Fatalf("cause = %v, want %v", context.Cause(run.ctx), errPreempted)
	}
	if !s.discard(queuedRepo) {
		t.Fatal("the run is not discarded")
	}
	s.removeJob(queuedRepo)

	got := queuedScans(s)
	want := scanRequest{repoID: queuedRepo, repoPath: "/repo", branch: "feature", opts: ScanOptions{Rebuild: true}}
	if len(got) != 2 || got[0] != want || got[1].repoID != "other" {
		t.Errorf("queue = %+v, want %+v in front of the other", got, want)
	}
	requireOpen(t, ended)
	takeScan(t, s)
	s.removeJob(queuedRepo)
	requireClosed(t, ended)
}

// A scan that runs, and is not a background one, is stopped by no other.
func TestOnlyBackgroundScansArePreempted(t *testing.T) {
	s := newIdleScanner()
	s.ScanAsync("a", "/repo", "main", ScanOptions{})
	run := takeScan(t, s)
	ended := s.ScanBackground("a", "/repo", "main", ScanOptions{})
	s.ScanAsync("b", "/repo", "main", ScanOptions{})

	if run.ctx.Err() != nil {
		t.Errorf("the scan was stopped: %v", context.Cause(run.ctx))
	}
	if s.discard("a") || s.discard("no-job") {
		t.Error("a run that was not stopped is discarded")
	}
	requireOpen(t, ended)
	s.removeJob("a")
	requireClosed(t, ended)
}

// recordEvents collects the events of the scanner. The function it returns gives
// them once all have arrived.
func recordEvents(s *Scanner) func() []notification.Notification {
	bus := notification.NewEventBus()
	s.SetEventBus(bus)
	var mu sync.Mutex
	var events []notification.Notification
	unsubscribe := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, e.Notification)
	})
	return func() []notification.Notification {
		unsubscribe()
		mu.Lock()
		defer mu.Unlock()
		return events
	}
}

// scanScript is a bash stand-in that reports one finding, or fails.
func scanScript(findings int) string {
	switch findings {
	case 0:
		return "exit 0"
	case 1:
		return oneFinding
	}
	return "echo broken; exit 1"
}

// TestBackgroundScanIsNewsOnlyWithMoreFindings scans repositories that have a
// stored result.
func TestBackgroundScanIsNewsOnlyWithMoreFindings(t *testing.T) {
	const failedScan = -1
	tests := []struct {
		name string
		// stored is how many vulnerabilities the last scan found, -1 for none.
		stored int
		// found is what this scan finds, or failedScan.
		found      int
		foreground bool
		wantSilent bool
	}{
		{name: "first scan, nothing found", stored: -1, wantSilent: true},
		{name: "first scan, a finding", stored: -1, found: 1},
		{name: "more than before", stored: 0, found: 1},
		{name: "as many as before", stored: 1, found: 1, wantSilent: true},
		{name: "fewer than before", stored: 2, found: 1, wantSilent: true},
		{name: "a failed scan", stored: -1, found: failedScan, wantSilent: true},
		{name: "not a background scan", stored: 1, found: 1, foreground: true},
		{name: "a failed scan that was asked for", stored: -1, found: failedScan, foreground: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			installBash(t, scanScript(tt.found))
			scanner := NewScanner(tempSecurityStore(t), nil)
			defer scanner.Stop()
			if tt.stored >= 0 {
				last := makeScanResult(nextRepo, tt.stored)
				last.ComputeSummary()
				if err := scanner.store.Save(last); err != nil {
					t.Fatal(err)
				}
			}
			events := recordEvents(scanner)

			requireClosed(t, scanner.submit(&scanRequest{
				repoID: nextRepo, repoPath: t.TempDir(), branch: "main",
				opts: ScanOptions{Background: !tt.foreground},
			}))

			got := events()
			if len(got) != 1 || got[0].Silent != tt.wantSilent {
				t.Errorf("events = %+v, want one, silent: %v", got, tt.wantSilent)
			}
		})
	}
}

func TestNoteBaselineOfAnUnreadableResult(t *testing.T) {
	s := newIdleScanner()
	s.store = tempSecurityStore(t)
	var logged []string
	s.log = func(format string, _ ...any) { logged = append(logged, format) }
	if err := os.WriteFile(filepath.Join(s.store.dir, "a"+stateFileExt), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.ensureJob("a")

	s.noteBaseline("a")

	if len(logged) != 1 || s.running["a"].baseline != 0 {
		t.Errorf("logged %q, baseline %d, want it logged and 0", logged, s.running["a"].baseline)
	}
}

// hangFirst is a bash stand-in of which the first command that is run in the hung
// repository and has name in it does not end. Every other scan finds one thing.
func hangFirst(t *testing.T, name string) (pid string) {
	t.Helper()
	once := filepath.Join(t.TempDir(), "once")
	t.Setenv("HUNG_ONCE", once)
	return installBash(t, `case "$PWD:$cmd" in
*`+hungRepo+`:*"`+name+`"*) if [ ! -e "$HUNG_ONCE" ]; then
  touch "$HUNG_ONCE"; mkdir -p artifacts/sboms; echo '{}' > artifacts/sboms/first.json; `+hang+`
fi ;; esac
`+oneFinding)
}

// TestScanStopsABackgroundScan runs the queue: the background scan that another
// stops saves nothing, and runs again after it.
func TestScanStopsABackgroundScan(t *testing.T) {
	tests := []struct {
		name string
		// hangs is the command of the background scan during which it is stopped.
		hangs    string
		sameRepo bool
		golem    bool
	}{
		{name: "during the scan", hangs: "gol validate"},
		{name: "during the build", hangs: "gol build", golem: true},
		{name: "for the same repository", hangs: "gol validate", sameRepo: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pid := hangFirst(t, tt.hangs)
			store := tempSecurityStore(t)
			scanner := NewScanner(store, nil)
			defer scanner.Stop()
			events := recordEvents(scanner)
			root := t.TempDir()
			hung, other := filepath.Join(root, hungRepo), filepath.Join(root, nextRepo)
			plainDir(t, "", hung)
			plainDir(t, "", other)

			ended := scanner.ScanBackground(hungRepo, hung, "main", ScanOptions{HasGolem: tt.golem})
			awaitFile(pid)
			id, path := nextRepo, other
			if tt.sameRepo {
				id, path = hungRepo, hung
			}
			scanner.ScanAsync(id, path, "main", ScanOptions{})

			requireClosed(t, ended)
			requireStopped(t, pid)
			requireComplete(t, store, hungRepo)
			want := []string{nextRepo, hungRepo}
			if tt.sameRepo {
				want = []string{hungRepo}
			} else {
				requireComplete(t, store, nextRepo)
			}
			var got []string
			for _, event := range events() {
				got = append(got, event.RepoID)
			}
			if strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("events of %q, want %q", got, want)
			}
		})
	}
}

func requireComplete(t *testing.T, store *Store, repoID string) {
	t.Helper()
	result, err := store.Get(repoID)
	if err != nil || result == nil {
		t.Fatalf("no result for %s: %v", repoID, err)
	}
	if result.Status != StatusComplete || len(result.Vulnerabilities) != 1 || result.Error != "" {
		t.Errorf("%s = %q with %s findings and error %q, want complete with 1", repoID,
			result.Status, strconv.Itoa(len(result.Vulnerabilities)), result.Error)
	}
}

// A background scan that is cancelled has failed, and does not run again.
func TestCancelledBackgroundScanIsNotRequeued(t *testing.T) {
	pid := installBash(t, hang)
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	defer scanner.Stop()

	ended := scanner.ScanBackground(hungRepo, t.TempDir(), "main", ScanOptions{})
	awaitFile(pid)
	scanner.Cancel(hungRepo)

	requireClosed(t, ended)
	result, err := store.Get(hungRepo)
	if err != nil || result == nil || result.Status != StatusFailed {
		t.Errorf("result = %+v, %v, want failed", result, err)
	}
}

// TestBackgroundScanIsComparedWithTheLastCompletedOne runs background scans one
// after another. One that fails has found nothing, which says nothing about what
// there is to find.
func TestBackgroundScanIsComparedWithTheLastCompletedOne(t *testing.T) {
	const (
		scanFails = -1
		scanHangs = -2
	)
	tests := []struct {
		name string
		// scans is what each finds, or how it fails.
		scans      []int
		wantSilent []bool
	}{
		{name: "the same after a failed scan", scans: []int{1, scanFails, 1}, wantSilent: []bool{false, true, true}},
		{name: "the same after a stopped scan", scans: []int{1, scanHangs, 1}, wantSilent: []bool{false, true, true}},
		{name: "the same after two failures", scans: []int{1, scanFails, scanHangs, 1}, wantSilent: []bool{false, true, true, true}},
		{name: "one more after a failed scan", scans: []int{0, scanFails, 1}, wantSilent: []bool{true, true, false}},
		{name: "none has completed before", scans: []int{scanFails, 1}, wantSilent: []bool{true, false}},
		{name: "found again after it was gone", scans: []int{1, 0, scanFails, 1}, wantSilent: []bool{false, true, true, false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scanner := NewScanner(tempSecurityStore(t), nil)
			defer scanner.Stop()
			events := recordEvents(scanner)
			repo := t.TempDir()

			for _, found := range tt.scans {
				scanner.scanTimeout = time.Minute
				if found == scanHangs {
					scanner.scanTimeout = shortTimeout
					installBash(t, hang)
				} else {
					installBash(t, scanScript(found))
				}
				requireClosed(t, scanner.ScanBackground(nextRepo, repo, "main", ScanOptions{}))
			}

			var silent []bool
			for _, event := range events() {
				silent = append(silent, event.Silent)
			}
			if !slices.Equal(silent, tt.wantSilent) {
				t.Errorf("silent = %v, want %v", silent, tt.wantSilent)
			}
		})
	}
}
