package jobs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// hearJobs returns the ids of the jobs that m says have ended.
func hearJobs(m *Manager) *[]string {
	told := &[]string{}
	m.OnEnd(func(job Job) { *told = append(*told, job.ID+" "+string(job.State)) })
	return told
}

func TestEachJobThatEndsIsToldOnce(t *testing.T) {
	m, queue := newManager(t)
	told := hearJobs(m)
	id := started(t, m, queue, StateRunning)
	m.look(t.Context())
	if len(*told) != 0 {
		t.Fatalf("told = %q while the job runs", *told)
	}
	setState(t, m.store, id, StateDone)
	m.look(t.Context())
	m.look(t.Context())
	if want := []string{id + " done"}; !slices.Equal(*told, want) {
		t.Errorf("told = %q, want %q", *told, want)
	}

	// A daemon that starts later does not say it again.
	next := NewManager(m.store, queue, m.tracked, t.Logf)
	again := hearJobs(next)
	next.look(t.Context())
	if len(*again) != 0 {
		t.Errorf("told = %q after a restart", *again)
	}
}

// One that ended while no daemon ran is told by the next.
func TestJobsThatEndedUnheardAreTold(t *testing.T) {
	m, queue := newManager(t)
	first := mustCreate(t, m.store, Record{Job: Job{State: StateFailed}}).ID
	second := mustCreate(t, m.store, Record{Job: Job{State: StateInterrupted}}).ID
	waiting := mustCreate(t, m.store, Record{Job: Job{State: StateQueued}}).ID
	m.look(t.Context()) // with nobody to tell, nothing is recorded
	told := hearJobs(m)
	queue.down, queue.broken = true, true // pueue has no part in it
	m.look(t.Context())
	want := []string{first + " failed", second + " interrupted"}
	if !slices.Equal(*told, want) {
		t.Errorf("told = %q, want %q", *told, want)
	}
	wantState(t, m.store, waiting, StateQueued)
}

// The job that reconciling ends is told at once.
func TestJobThatIsBuriedIsTold(t *testing.T) {
	m, queue := newManager(t)
	told := hearJobs(m)
	id := started(t, m, queue, StateRunning)
	queue.set(id, "done")
	m.look(t.Context())
	if want := []string{id + " interrupted"}; !slices.Equal(*told, want) {
		t.Errorf("told = %q, want %q", *told, want)
	}
}

// Without pueue a job whose runner is gone still ends.
func TestJobsWhoseRunnerIsGoneEndWithoutPueue(t *testing.T) {
	ran, _ := group(t, "gone-job", "echo started")
	eventually(t, "the runner ends", func() bool { return !realProcesses.running(ran) })
	for name, tt := range map[string]struct {
		runner *Process
		state  State
		want   State
	}{
		"gone":            {&Process{PID: ran.PID, Started: ran.Started}, StateRunning, StateInterrupted},
		"not recorded":    {nil, StateRunning, StateRunning},
		"nothing known":   {&Process{PID: ran.PID}, StateRunning, StateRunning},
		"not started yet": {&Process{PID: ran.PID, Started: ran.Started}, StateQueued, StateQueued},
	} {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t)
			queue.down, queue.broken = true, true
			id := mustCreate(t, m.store, Record{Job: Job{State: tt.state}, Runner: tt.runner}).ID
			m.look(t.Context())
			wantState(t, m.store, id, tt.want)
		})
	}
}

func TestPruneMakesNoDirectory(t *testing.T) {
	store := NewStoreWithDir(t.TempDir() + "/jobs")
	if removed, err := store.Prune(keepFor, keepCount); err != nil || len(removed) != 0 {
		t.Errorf("Prune() = %v, %v", removed, err)
	}
	if _, err := store.List(Filter{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the directory was made: %v", err)
	}
}

// A job that cannot be recorded as told is not told, or it would be told again
// each time.
func TestJobThatCannotBeRecordedIsNotTold(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes to a directory that is read-only")
	}
	m, _ := newManager(t)
	told := hearJobs(m)
	mustCreate(t, m.store, Record{Job: Job{State: StateDone}})
	if err := os.Chmod(m.store.dir, 0o500); err != nil { //nolint:gosec // a directory has to be searchable
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(m.store.dir, dirPerm) })
	m.announce()
	if len(*told) != 0 {
		t.Errorf("told = %q", *told)
	}
}

func TestAnnounceWithoutADirectoryOfJobs(t *testing.T) {
	m, _ := newManager(t)
	told := hearJobs(m)
	// A file where the directory should be cannot be listed.
	m.store = NewStoreWithDir(filepath.Join(t.TempDir(), "jobs"))
	if err := os.WriteFile(m.store.dir, nil, filePerm); err != nil {
		t.Fatal(err)
	}
	m.announce()
	if len(*told) != 0 {
		t.Errorf("told = %q", *told)
	}
}

// A runner that recorded its end on its way out is left as it said.
func TestOrphanThatHasEnded(t *testing.T) {
	m, queue := newManager(t)
	ran, _ := group(t, "ended-job", "echo started")
	eventually(t, "the runner ends", func() bool { return !realProcesses.running(ran) })
	rec := mustCreate(t, m.store, Record{Job: Job{State: StateRunning}, Runner: &ran})
	stale := []*Record{rec}
	setState(t, m.store, rec.ID, StateDone)
	m.buryOrphans(t.Context(), stale)
	queue.wantCalls(t)
	if got, err := m.store.Get(rec.ID); err != nil || got.State != StateDone {
		t.Errorf("job = %+v, %v", got, err)
	}
}
