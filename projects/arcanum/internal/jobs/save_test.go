package jobs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/jobs/pueue"
)

// savedJobs has m save jobs into the list it returns, or fail with *failure.
func savedJobs(m *Manager, failure *error) *[]string {
	saved := &[]string{}
	m.SaveEnded(func(_ context.Context, rec *Record) error {
		if *failure != nil {
			return *failure
		}
		*saved = append(*saved, rec.ID)
		return nil
	})
	return saved
}

func TestEachJobThatEndsIsSavedOnce(t *testing.T) {
	m, queue := newManager(t)
	var failure error
	saved := savedJobs(m, &failure)
	first := mustCreate(t, m.store, Record{Job: Job{State: StateDone}}).ID
	second := started(t, m, queue, StateRunning)
	m.look(t.Context())
	setState(t, m.store, second, StateFailed)
	m.look(t.Context())
	// Nor does a daemon that starts later save them again.
	next := NewManager(m.store, queue, m.tracked, t.Logf)
	again := savedJobs(next, &failure)
	next.look(t.Context())
	if want := []string{first, second}; !slices.Equal(*saved, want) || len(*again) != 0 {
		t.Errorf("saved = %q and %q, want %q once", *saved, *again, want)
	}
}

// A job that cannot be saved is tried again, and is told of all the same.
func TestSaveIsTriedAgain(t *testing.T) {
	m, _ := newManager(t)
	failure := errors.New("disk full")
	saved, told := savedJobs(m, &failure), hearJobs(m)
	id := mustCreate(t, m.store, Record{Job: Job{State: StateDone}}).ID
	if wait := m.look(t.Context()); wait != retryEvery {
		t.Errorf("looks again after %s, want %s", wait, retryEvery)
	}
	if len(*told) != 1 {
		t.Errorf("told = %q", *told)
	}
	failure = nil
	if wait := m.look(t.Context()); wait != 0 {
		t.Errorf("looks again after %s, want not to", wait)
	}
	if !slices.Equal(*saved, []string{id}) {
		t.Errorf("saved = %q, want %q", *saved, id)
	}
}

func TestSaveWithoutADirectoryOfJobs(t *testing.T) {
	m, _ := newManager(t)
	var failure error
	savedJobs(m, &failure)
	m.store = NewStoreWithDir(filepath.Join(t.TempDir(), "jobs"))
	if err := os.WriteFile(m.store.dir, nil, filePerm); err != nil {
		t.Fatal(err)
	}
	if !m.saveEnded(t.Context()) {
		t.Error("jobs that cannot be listed count as saved")
	}
}

// Only Delete says that the job is about to be removed.
func TestSaveIsToldOfADelete(t *testing.T) {
	m, _ := newManager(t)
	var removing []bool
	m.SaveEnded(func(_ context.Context, rec *Record) error {
		removing = append(removing, rec.Removing)
		return errors.New("not now")
	})
	id := mustCreate(t, m.store, Record{Job: Job{State: StateDone}}).ID
	m.look(t.Context())
	if err := m.Delete(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(removing, []bool{false, true}) {
		t.Errorf("removing = %v", removing)
	}
}

// Whatever removes a job has it saved first.
func TestJobIsSavedBeforeItGoes(t *testing.T) {
	for name, remove := range map[string]func(m *Manager, id string) error{
		"deleted": func(m *Manager, id string) error { return m.Delete(t.Context(), id) },
		"pruned": func(m *Manager, _ string) error {
			m.now = func() time.Time { return time.Now().Add(2 * keepFor) }
			m.store.now = m.now
			m.look(t.Context())
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := newManager(t)
			var failure error
			saved := savedJobs(m, &failure)
			id := mustCreate(t, m.store, Record{Job: Job{State: StateDone}}).ID
			if err := remove(m, id); err != nil {
				t.Fatal(err)
			}
			if _, err := m.store.Get(id); !errors.Is(err, ErrNotFound) {
				t.Errorf("the job is there still: %v", err)
			}
			if !slices.Equal(*saved, []string{id}) {
				t.Errorf("saved = %q, want %q", *saved, id)
			}
		})
	}
}

// A delete that is given up on while it saves leaves the job, to be saved.
func TestDeleteWhoseContextEndsWhileSaving(t *testing.T) {
	m, queue := newManager(t)
	ctx, cancel := context.WithCancel(t.Context())
	m.SaveEnded(func(context.Context, *Record) error {
		cancel()
		return ctx.Err()
	})
	id := mustCreate(t, m.store, Record{Job: Job{State: StateDone}}).ID
	if err := m.Delete(ctx, id); !errors.Is(err, context.Canceled) {
		t.Errorf("Delete() = %v, want context.Canceled", err)
	}
	if _, err := m.store.Get(id); err != nil {
		t.Errorf("the job is gone: %v", err)
	}
	queue.wantCalls(t)
}

func TestDeleteSavesNoUnfinishedJob(t *testing.T) {
	m, queue := newManager(t)
	var failure error
	saved := savedJobs(m, &failure)
	id := started(t, m, queue, StateRunning)
	if err := m.Delete(t.Context(), id); !errors.Is(err, ErrUnfinished) || len(*saved) != 0 {
		t.Errorf("Delete() = %v, saved = %q", err, *saved)
	}
}

func TestReadTail(t *testing.T) {
	long := strings.Repeat("x", maxOutputLine+1)
	for name, tt := range map[string]struct {
		printed string
		limit   int64
		want    []string
		cut     bool
	}{
		"nothing":                 {printed: "", limit: 8},
		"all of it":               {printed: "one\n\nlast", limit: 100, want: []string{"one", "", "last"}},
		"just the limit":          {printed: "one\ntwo\n", limit: 8, want: []string{"one", "two"}},
		"from a line's start":     {printed: "one\ntwo\nsix\n", limit: 8, want: []string{"two", "six"}, cut: true},
		"not from within a line":  {printed: "one\ntwo\nsix\n", limit: 7, want: []string{"six"}, cut: true},
		"the end of a long line":  {printed: "abcdefgh", limit: 3, want: []string{"fgh"}, cut: true},
		"a long line that ended":  {printed: "abcdefgh\n", limit: 3, want: []string{"gh"}, cut: true},
		"not within a character":  {printed: "ééé", limit: 3, want: []string{"é"}, cut: true},
		"a line that is in parts": {printed: long, limit: maxOutputLine * 2, want: []string{long[:maxOutputLine], "x"}},
	} {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t)
			id := printedBy(t, m, queue, tt.printed)
			got, cut, err := m.ReadTail(t.Context(), id, tt.limit)
			if err != nil || cut != tt.cut || !slices.Equal(got, tt.want) {
				t.Errorf("ReadTail() = %.40q, %v, %v, want %.40q, %v", got, cut, err, tt.want, tt.cut)
			}
		})
	}
}

// printedBy is the id of a job that has ended, having printed printed.
func printedBy(t *testing.T, m *Manager, queue *fakeQueue, printed string) string {
	t.Helper()
	id := started(t, m, queue, StateRunning)
	setState(t, m.store, id, StateDone)
	queue.set(id, pueue.StateDone)
	log := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(log, []byte(printed), filePerm); err != nil {
		t.Fatal(err)
	}
	queue.logs[id] = log
	return id
}

func TestReadTailWithoutOutput(t *testing.T) {
	m, queue := newManager(t)
	id := started(t, m, queue, StateRunning) // it has no log
	if _, _, err := m.ReadTail(t.Context(), id, 8); !errors.Is(err, pueue.ErrNoLog) {
		t.Errorf("ReadTail() without a log = %v, want ErrNoLog", err)
	}
	if err := queue.Kill(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := queue.Remove(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.ReadTail(t.Context(), id, 8); !errors.Is(err, pueue.ErrNoTask) {
		t.Errorf("ReadTail() without a task = %v, want ErrNoTask", err)
	}
	if _, _, err := m.ReadTail(t.Context(), "none", 8); !errors.Is(err, ErrNotFound) {
		t.Errorf("ReadTail() of none = %v", err)
	}
	queue.down, queue.broken = true, true
	queue.fail["log"] = errQueue
	if _, _, err := m.ReadTail(t.Context(), id, 8); !errors.Is(err, errQueue) {
		t.Errorf("ReadTail() without a queue = %v", err)
	}
}

// A job whose save fails can be deleted all the same, and is then not saved.
func TestDeleteOfAJobThatCannotBeSaved(t *testing.T) {
	m, _ := newManager(t)
	failure := errors.New("disk full")
	saved := savedJobs(m, &failure)
	id := mustCreate(t, m.store, Record{Job: Job{State: StateDone}}).ID
	if err := m.Delete(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	failure = nil
	m.look(t.Context())
	if _, err := m.store.Get(id); !errors.Is(err, ErrNotFound) || len(*saved) != 0 {
		t.Errorf("Get() = %v, saved = %q, want the job gone and not saved", err, *saved)
	}
}

func TestStartWithoutPueue(t *testing.T) {
	m, queue := newManager(t)
	queue.down, queue.broken = true, true
	if _, err := m.Start(t.Context(), commandSpec("")); !errors.Is(err, ErrUnavailable) || !errors.Is(err, errQueue) {
		t.Errorf("Start() = %v, want ErrUnavailable", err)
	}
	if left, err := m.List(""); err != nil || len(left) != 0 {
		t.Errorf("jobs = %v, %v, want none", left, err)
	}
}

// Only a kind that says so runs without a repository.
func TestKindThatNeedsARepository(t *testing.T) {
	rec := &Record{Job: Job{Kind: "other"}}
	if err := (kind{}).checkRepo(rec, func() []string { return []string{""} }); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("checkRepo() = %v, want ErrNotAllowed", err)
	}
	if err := (kind{withoutRepo: true}).checkRepo(rec, nil); err != nil {
		t.Errorf("checkRepo() = %v", err)
	}
}
