package usage

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
)

const (
	featureRepos = "Repositories view"
	featurePRs   = "Pull Requests view"
	sourceAPI    = "API"
)

// clockStore returns a store whose clock the test moves by hand.
func clockStore(t *testing.T, dir string) (*Store, *time.Time) {
	t.Helper()
	at := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	s := NewStore(dir)
	s.now = func() time.Time { return at }
	s.Reset()
	return s, &at
}

func TestFeaturesAreCountedAndSorted(t *testing.T) {
	s, at := clockStore(t, "")
	s.Feature(featurePRs)
	s.Feature(featureRepos)
	*at = at.Add(time.Hour)
	s.Feature(featureRepos)
	s.Feature("")

	report := s.Report(2)
	if len(report.Features) != 2 || report.Features[0].Name != featureRepos || report.Features[0].Count != 2 {
		t.Fatalf("features = %+v, want %q first with 2 uses", report.Features, featureRepos)
	}
	if !report.Features[0].Last.Equal(*at) {
		t.Errorf("last = %v, want %v", report.Features[0].Last, *at)
	}
	want := []DayRow{{Date: "2026-12-23", Count: 0}, {Date: "2026-12-24", Count: 3}}
	if len(report.Days) != 2 || report.Days[0] != want[0] || report.Days[1] != want[1] {
		t.Errorf("days = %+v, want %+v", report.Days, want)
	}
}

func TestErrorsAreGroupedTrimmedAndCapped(t *testing.T) {
	s, at := clockStore(t, "")
	s.Error(sourceAPI, "boom")
	*at = at.Add(time.Minute)
	s.Error(sourceAPI, "boom")
	s.Error("Docs", strings.Repeat("x", maxMessageLen+50))
	s.Error(sourceAPI, "")

	report := s.Report(0)
	if len(report.Errors) != 2 {
		t.Fatalf("errors = %d groups, want 2", len(report.Errors))
	}
	for _, group := range report.Errors {
		if group.Source == sourceAPI && group.Count != 2 {
			t.Errorf("API group count = %d, want 2", group.Count)
		}
		if len(group.Message) > maxMessageLen {
			t.Errorf("message length = %d, want at most %d", len(group.Message), maxMessageLen)
		}
	}

	for i := range maxErrors + 10 {
		*at = at.Add(time.Second)
		s.Error(sourceAPI, "distinct "+strconv.Itoa(i))
	}
	report = s.Report(0)
	if len(report.Errors) != maxErrors {
		t.Errorf("errors = %d groups, want the cap of %d", len(report.Errors), maxErrors)
	}
	if report.Errors[0].Message != "distinct "+strconv.Itoa(maxErrors+9) {
		t.Errorf("newest error = %q, want the last one recorded", report.Errors[0].Message)
	}
}

func TestCantripsKeepAMedianOfRecentRuns(t *testing.T) {
	s, _ := clockStore(t, "")
	s.Cantrip("fetch", 100*time.Millisecond, false)
	s.Cantrip("fetch", 300*time.Millisecond, true)
	s.Cantrip("fetch", 200*time.Millisecond, false)
	s.Cantrip("prune", time.Second, false)
	s.Cantrip("", time.Second, false)

	rows := s.Report(0).Cantrips
	if len(rows) != 2 || rows[0].Name != "fetch" {
		t.Fatalf("cantrips = %+v, want fetch first", rows)
	}
	if rows[0].Runs != 3 || rows[0].Failed != 1 || rows[0].MedianMs != 200 {
		t.Errorf("fetch = %+v, want 3 runs, 1 failed, median 200ms", rows[0])
	}

	for range maxDurations + 5 {
		s.Cantrip("prune", 2*time.Second, false)
	}
	if got := len(s.data.Cantrips["prune"].DurationsMs); got != maxDurations {
		t.Errorf("kept durations = %d, want %d", got, maxDurations)
	}
}

func TestMedian(t *testing.T) {
	tests := []struct {
		in   []int64
		want int64
	}{
		{in: nil, want: 0},
		{in: []int64{5}, want: 5},
		{in: []int64{4, 2}, want: 3},
	}
	for _, tc := range tests {
		if got := median(tc.in); got != tc.want {
			t.Errorf("median(%v) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestOldDaysAreDropped(t *testing.T) {
	s, at := clockStore(t, "")
	for range maxDays + 20 {
		s.Feature(featureRepos)
		*at = at.AddDate(0, 0, 1)
	}
	if got := len(s.data.Days); got > maxDays+1 {
		t.Errorf("days kept = %d, want at most %d", got, maxDays+1)
	}
}

func TestRecordSurvivesARestartAndResets(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested")
	s, _ := clockStore(t, dir)
	s.Feature(featureRepos)
	s.Error(sourceAPI, "boom")
	s.Cantrip("fetch", time.Second, true)

	reloaded := NewStore(dir).Report(1)
	if len(reloaded.Features) != 1 || len(reloaded.Errors) != 1 || len(reloaded.Cantrips) != 1 {
		t.Fatalf("reloaded = %+v, want one of each", reloaded)
	}

	s.Reset()
	if empty := NewStore(dir).Report(1); len(empty.Features)+len(empty.Errors)+len(empty.Cantrips) != 0 {
		t.Errorf("after reset = %+v, want nothing", empty)
	}
}

func TestUnreadableFilesStartAfresh(t *testing.T) {
	tests := []struct{ name, content string }{
		{name: "not json", content: "{nope"},
		{name: "null maps", content: `{"since":"2026-12-01T00:00:00Z"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, fileName), []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			s := NewStore(dir)
			s.Feature(featureRepos)
			s.Error(sourceAPI, "boom")
			s.Cantrip("fetch", time.Second, false)
			if got := s.Report(0); len(got.Features) != 1 {
				t.Errorf("features = %+v, want one", got.Features)
			}
		})
	}
}

func TestNilStoreIgnoresEverything(t *testing.T) {
	var s *Store
	s.Feature(featureRepos)
	s.Error(sourceAPI, "boom")
	s.Cantrip("fetch", time.Second, false)
	s.Reset()
	if got := s.Report(3); got.Features == nil || got.Days == nil || len(got.Features) != 0 {
		t.Errorf("nil store report = %+v, want empty lists", got)
	}
}

func TestUnwritableDirectoryIsTolerated(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(filepath.Join(blocker, "under-a-file"))
	s.Feature(featureRepos)
	if got := s.Report(0); len(got.Features) != 1 {
		t.Errorf("features = %+v, want the in-memory record to still work", got.Features)
	}
}

func TestAFileThatCannotBeUsedIsNeverOverwritten(t *testing.T) {
	const broken = "{not json"
	tests := []struct {
		name string
		file string
		// setup makes the file that cannot be used.
		setup func(path string) error
		// kept is where its content is after a save, "" for a directory.
		kept    func(path string) string
		wantLog string
	}{
		{
			name:    "unparsable file is moved aside",
			setup:   func(path string) error { return os.WriteFile(path, []byte(broken), filePerm) },
			kept:    func(path string) string { return path + atomicfile.CorruptSuffix + "*" },
			wantLog: "moved it to",
		},
		{
			name:    "unreadable path is left alone",
			setup:   func(path string) error { return os.Mkdir(path, dirPerm) },
			wantLog: "not being saved",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, fileName)
			if err := tt.setup(path); err != nil {
				t.Fatalf("setup: %v", err)
			}
			var lines []string

			s := NewStore(dir, WithLogger(func(format string, args ...any) {
				lines = append(lines, fmt.Sprintf(format, args...))
			}))
			s.Feature(featureRepos)

			if len(lines) != 1 || !strings.Contains(lines[0], tt.wantLog) {
				t.Errorf("log = %q, want one line with %q", lines, tt.wantLog)
			}
			if len(s.Report(0).Features) != 1 {
				t.Error("the feature was not recorded")
			}
			if tt.kept == nil {
				if info, err := os.Stat(path); err != nil || !info.IsDir() {
					t.Errorf("path was replaced: %v", err)
				}
				return
			}
			matches, err := filepath.Glob(tt.kept(path))
			if err != nil || len(matches) != 1 {
				t.Fatalf("aside files = %v, %v, want one", matches, err)
			}
			if content, err := os.ReadFile(matches[0]); err != nil || string(content) != broken {
				t.Errorf("aside content = %q, %v", content, err)
			}
			if len(NewStore(dir).Report(0).Features) != 1 {
				t.Error("the new record was not saved")
			}
		})
	}
}

func TestAFileThatCannotBeMovedIsKept(t *testing.T) {
	var lines []string
	s := NewStore("", WithLogger(func(format string, args ...any) {
		lines = append(lines, fmt.Sprintf(format, args...))
	}))
	// Nothing to move, so the rename fails.
	s.path = filepath.Join(t.TempDir(), fileName)

	s.keepAside(os.ErrInvalid)

	if s.path != "" || len(lines) != 1 || !strings.Contains(lines[0], "aside") {
		t.Errorf("path = %q, log = %q, want memory only and one line", s.path, lines)
	}
}
