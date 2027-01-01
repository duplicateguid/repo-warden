package jobs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/safepath"
)

const (
	testRepo  = "repo-id"
	testLabel = "make test"
)

var testNow = time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

// testStore returns a store in a directory that does not exist yet.
func testStore(t *testing.T) *Store {
	t.Helper()
	s := NewStoreWithDir(filepath.Join(t.TempDir(), "jobs"))
	s.now = func() time.Time { return testNow }
	return s
}

func mustCreate(t *testing.T, s *Store, rec Record) *Record {
	t.Helper()
	saved, err := s.Create(rec)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return saved
}

func ids(records []*Record) []string {
	out := make([]string, len(records))
	for i, r := range records {
		out[i] = r.ID
	}
	return out
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), filePerm); err != nil {
		t.Fatal(err)
	}
}

func TestNewStoreUsesTheConfigDirectory(t *testing.T) {
	if got := NewStore().dir; got != config.JobsDir() {
		t.Errorf("dir = %q, want %q", got, config.JobsDir())
	}
}

func TestCreateAndGet(t *testing.T) {
	s := testStore(t)
	task := 0
	saved := mustCreate(t, s, Record{
		Job:      Job{ID: "../chosen", Kind: KindCommand, RepoID: testRepo, Label: testLabel, TaskID: &task},
		RepoPath: "/repo",
		Input:    json.RawMessage(`{"command":"ls"}`),
	})
	if saved.ID == "../chosen" || len(saved.ID) < 26 || saved.ID != strings.ToLower(saved.ID) {
		t.Errorf("id = %q, want a new lower-case random one", saved.ID)
	}
	if saved.State != StateQueued || !saved.CreatedAt.Equal(testNow) {
		t.Errorf("state %q made %v", saved.State, saved.CreatedAt)
	}
	if other := mustCreate(t, s, Record{Job: Job{State: StateRunning}}); other.ID == saved.ID || other.State != StateRunning {
		t.Errorf("second job = %q %q", other.ID, other.State)
	}

	got, err := s.Get(saved.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Label != testLabel || got.RepoPath != "/repo" || string(got.Input) != `{"command":"ls"}` {
		t.Errorf("got %+v", got)
	}
	if got.TaskID == nil || *got.TaskID != 0 || got.Steps == nil {
		t.Errorf("task %v steps %v", got.TaskID, got.Steps)
	}
	for path, want := range map[string]os.FileMode{s.dir: dirPerm, filepath.Join(s.dir, saved.ID+fileExt): filePerm} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s has mode %o, want %o", path, info.Mode().Perm(), want)
		}
	}
}

func TestJobLeavesOutWhatOnlyTheRunnerReads(t *testing.T) {
	rec := Record{RepoPath: "/secret", Input: json.RawMessage(`"secret"`)}
	data, err := json.Marshal(rec.Job)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret") {
		t.Errorf("Job holds what is not for clients: %s", data)
	}
}

func TestJ5_IDsFromOutsideReachNoOtherFile(t *testing.T) {
	s := testStore(t)
	for _, id := range []string{"", ".", "..", "../x", "a/b", `a\b`, "/etc/passwd"} {
		t.Run(id, func(t *testing.T) {
			_, getErr := s.Get(id)
			_, updateErr := s.Update(id, func(*Record) error { return nil })
			for _, err := range []error{getErr, updateErr, s.Delete(id)} {
				if !errors.Is(err, safepath.ErrInvalidName) {
					t.Errorf("err = %v, want ErrInvalidName", err)
				}
			}
		})
	}
}

func TestGetFailures(t *testing.T) {
	s := testStore(t)
	if _, err := s.Get("missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	if _, err := s.Update("missing", func(*Record) error { return nil }); !errors.Is(err, ErrNotFound) {
		t.Errorf("updating a missing job: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(s.dir, "dir"+fileExt), dirPerm); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.dir, "broken"+fileExt), "{")
	writeFile(t, filepath.Join(s.dir, "liar"+fileExt), `{"id":"someone-else"}`)
	for _, id := range []string{"dir", "broken", "liar"} {
		if _, err := s.Get(id); err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("%s: err = %v", id, err)
		}
	}
	records, err := s.List(Filter{})
	if err != nil || len(records) != 0 {
		t.Errorf("List = %v, %v; want the unreadable files left out", ids(records), err)
	}
}

func TestUpdate(t *testing.T) {
	s := testStore(t)
	saved := mustCreate(t, s, Record{Job: Job{Label: testLabel}})
	code := 2
	updated, err := s.Update(saved.ID, func(r *Record) error {
		r.ID, r.State, r.ExitCode, r.Steps = "../elsewhere", StateFailed, &code, nil
		return nil
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.ID != saved.ID || updated.Steps == nil {
		t.Errorf("updated = %+v", updated)
	}

	refused := errors.New("refused")
	if _, err := s.Update(saved.ID, func(r *Record) error { r.Label = "lost"; return refused }); !errors.Is(err, refused) {
		t.Errorf("err = %v, want the change's own", err)
	}
	if _, err := s.Update(saved.ID, func(r *Record) error { r.Input = json.RawMessage("{"); return nil }); err == nil {
		t.Error("an input that is not JSON was saved")
	}
	got, err := s.Get(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != StateFailed || got.Label != testLabel || got.ExitCode == nil || *got.ExitCode != code {
		t.Errorf("got %+v", got)
	}
}

// Each writer has its own Store, as the daemon and a runner do, so only the
// lock on the directory keeps one from overwriting another's step.
func TestUpdatesFromSeveralWritersAreAllKept(t *testing.T) {
	const writers, rounds = 8, 25
	s := testStore(t)
	saved := mustCreate(t, s, Record{})

	var group sync.WaitGroup
	for w := range writers {
		group.Go(func() {
			other := NewStoreWithDir(s.dir)
			for i := range rounds {
				_, err := other.Update(saved.ID, func(r *Record) error {
					r.Steps = append(r.Steps, Step{Name: strconv.Itoa(w*rounds + i)})
					return nil
				})
				if err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	group.Wait()

	got, err := s.Get(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Steps) != writers*rounds {
		t.Errorf("%d steps kept, want %d", len(got.Steps), writers*rounds)
	}
}

func TestDelete(t *testing.T) {
	s := testStore(t)
	saved := mustCreate(t, s, Record{})
	for range 2 {
		if err := s.Delete(saved.ID); err != nil {
			t.Fatalf("Delete: %v", err)
		}
	}
	if _, err := s.Get(saved.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("after Delete: %v", err)
	}
	full := filepath.Join(s.dir, "full"+fileExt)
	if err := os.MkdirAll(filepath.Join(full, "child"), dirPerm); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("full"); err == nil {
		t.Error("removing a directory with content succeeded")
	}
}

func TestList(t *testing.T) {
	s := testStore(t)
	if records, err := s.List(Filter{}); err != nil || records == nil || len(records) != 0 {
		t.Fatalf("List without a directory = %v, %v", records, err)
	}
	at := testNow
	s.now = func() time.Time { at = at.Add(time.Minute); return at }
	oldest := mustCreate(t, s, Record{Job: Job{RepoID: testRepo, State: StateDone}})
	middle := mustCreate(t, s, Record{Job: Job{State: StateRunning}})
	newest := mustCreate(t, s, Record{Job: Job{RepoID: testRepo}})
	writeFile(t, filepath.Join(s.dir, "leftover.json.1.1.tmp"), "{}")

	tests := []struct {
		name   string
		filter Filter
		want   []string
	}{
		{name: "all, newest first", want: []string{newest.ID, middle.ID, oldest.ID}},
		{name: "by state", filter: Filter{States: []State{StateRunning, StateDone}}, want: []string{middle.ID, oldest.ID}},
		{name: "by repo", filter: Filter{RepoID: testRepo}, want: []string{newest.ID, oldest.ID}},
		{name: "by both", filter: Filter{RepoID: testRepo, States: []State{StateQueued}}, want: []string{newest.ID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			records, err := s.List(tt.filter)
			if err != nil || !slices.Equal(ids(records), tt.want) {
				t.Errorf("List = %v, %v; want %v", ids(records), err, tt.want)
			}
		})
	}
}

func TestNewestFirstBreaksTiesByID(t *testing.T) {
	a, b := &Record{Job: Job{ID: "a"}}, &Record{Job: Job{ID: "b"}}
	if newestFirst(a, b) >= 0 || newestFirst(b, a) <= 0 {
		t.Error("jobs made at once are not ordered by id")
	}
}

func TestPrune(t *testing.T) {
	ago := func(d time.Duration) time.Time { return testNow.Add(-d) }
	// Named by label. "undated" has no end time, so the time it was made counts.
	jobs := []Job{
		{Label: "recent", State: StateDone, FinishedAt: ago(time.Hour)},
		{Label: "older", State: StateFailed, FinishedAt: ago(2 * time.Hour)},
		{Label: "old", State: StateCancelled, FinishedAt: ago(48 * time.Hour)},
		{Label: "undated", State: StateInterrupted},
		{Label: "running", State: StateRunning},
		{Label: "queued", State: StateQueued},
	}
	tests := []struct {
		name     string
		maxAge   time.Duration
		maxCount int
		want     []string
	}{
		{name: "no limits"},
		{name: "by age", maxAge: 24 * time.Hour, want: []string{"old"}},
		{name: "by count", maxCount: 2, want: []string{"old", "older"}},
		{name: "by both", maxAge: 90 * time.Minute, maxCount: 3, want: []string{"old", "older"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := testStore(t)
			labels := map[string]string{}
			for _, job := range jobs {
				s.now = func() time.Time { return ago(72 * time.Hour) }
				if job.Label == "undated" {
					s.now = func() time.Time { return ago(time.Minute) }
				}
				labels[mustCreate(t, s, Record{Job: job}).ID] = job.Label
			}
			s.now = func() time.Time { return testNow }

			removed, err := s.Prune(tt.maxAge, tt.maxCount)
			if err != nil {
				t.Fatalf("Prune: %v", err)
			}
			var got []string
			for _, id := range removed {
				got = append(got, labels[id])
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("removed %v, want %v", got, tt.want)
			}
			left, err := s.List(Filter{})
			if err != nil || len(left) != len(jobs)-len(tt.want) {
				t.Errorf("%d left, %v", len(left), err)
			}
		})
	}
}

func TestPruneReportsWhatItCannotRemove(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes files from a read-only directory")
	}
	s := testStore(t)
	mustCreate(t, s, Record{Job: Job{State: StateDone, FinishedAt: testNow.Add(-time.Hour)}})
	if err := os.Chmod(s.dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(s.dir, dirPerm) })

	removed, err := s.Prune(time.Minute, 0)
	if err == nil || len(removed) != 0 {
		t.Errorf("Prune = %v, %v", removed, err)
	}
	if _, err := s.Create(Record{}); err == nil {
		t.Error("Create in a read-only directory succeeded")
	}
}

func TestUnusableDirectory(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	writeFile(t, blocker, "")
	s := NewStoreWithDir(blocker)

	if _, err := s.Create(Record{}); err == nil {
		t.Error("Create succeeded")
	}
	if _, err := s.List(Filter{}); err == nil {
		t.Error("List succeeded")
	}
	if _, err := s.Prune(time.Hour, 1); err == nil {
		t.Error("Prune succeeded")
	}
}

func TestLockDirFails(t *testing.T) {
	if _, err := lockDir(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Skip("no directory locks on this platform")
	}
}
