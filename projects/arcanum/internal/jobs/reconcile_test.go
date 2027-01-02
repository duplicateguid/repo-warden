//go:build linux

package jobs

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/safepath"
)

func TestReconcileSettles(t *testing.T) {
	const noTask = pueue.State("")
	tests := map[string]struct {
		job  State
		task pueue.State
		// unadded is a job whose task was not added yet, as far as its record says.
		unadded bool
		age     time.Duration
		want    State
	}{
		"waits":                       {job: StateQueued, task: pueue.StateQueued, want: StateQueued},
		"runs":                        {job: StateRunning, task: pueue.StateRunning, want: StateRunning},
		"is paused":                   {job: StateRunning, task: pueue.StatePaused, want: StateRunning},
		"in a state that is new":      {job: StateRunning, task: pueue.StateUnknown, want: StateRunning},
		"has just started":            {job: StateQueued, task: pueue.StateRunning, want: StateQueued},
		"ended without a word":        {job: StateRunning, task: pueue.StateDone, want: StateInterrupted},
		"never began":                 {job: StateQueued, task: pueue.StateDone, want: StateInterrupted},
		"has no task any more":        {job: StateRunning, task: noTask, want: StateInterrupted},
		"has none any more, queued":   {job: StateQueued, task: noTask, want: StateInterrupted},
		"is being added":              {job: StateQueued, task: noTask, unadded: true, want: StateQueued},
		"was never added":             {job: StateQueued, task: noTask, unadded: true, age: 2 * addGrace, want: StateInterrupted},
		"was added, but not recorded": {job: StateRunning, task: pueue.StateRunning, unadded: true, age: 2 * addGrace, want: StateRunning},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t)
			rec := Record{Job: Job{Kind: KindCommand, State: tt.job, Steps: []Step{{Name: "a", State: StateDone}, {Name: "b", State: StateRunning}}}}
			if !tt.unadded {
				rec.TaskID = new(int)
			}
			made, err := m.store.Create(rec)
			if err != nil {
				t.Fatal(err)
			}
			if tt.task != noTask {
				queue.set(made.ID, tt.task)
			}
			m.now = func() time.Time { return time.Now().Add(tt.age) }
			unfinished, err := m.reconcile(t.Context())
			if err != nil || unfinished == tt.want.Finished() {
				t.Errorf("reconcile() = %v, %v", unfinished, err)
			}
			got := wantState(t, m.store, made.ID, tt.want)
			if got.State.Finished() && (got.Steps[0].State != StateDone || got.Steps[1].State != tt.want) {
				t.Errorf("steps = %+v", got.Steps)
			}
			queue.wantCalls(t)
		})
	}
}

// What the runner writes after the jobs were listed counts.
func TestReconcileReadsTheFileAfterTheStatus(t *testing.T) {
	m, queue := newManager(t)
	id := started(t, m, queue, StateRunning)
	queue.before["status"] = func(string) {
		_, _ = m.store.Update(id, func(rec *Record) error { rec.end(StateDone, time.Now()); return nil })
		queue.set(id, pueue.StateDone)
	}
	if unfinished, err := m.reconcile(t.Context()); err != nil || unfinished {
		t.Errorf("reconcile() = %v, %v", unfinished, err)
	}
	wantState(t, m.store, id, StateDone)
}

func TestReconcileOfAJobThatIsDeletedMeanwhile(t *testing.T) {
	m, queue := newManager(t)
	id := started(t, m, queue, StateRunning)
	queue.set(id, pueue.StateDone)
	queue.before["status"] = func(string) { _ = m.store.Delete(id) }
	if unfinished, err := m.reconcile(t.Context()); err != nil || unfinished {
		t.Errorf("reconcile() = %v, %v", unfinished, err)
	}
	if queue.has(id) {
		t.Error("its task was kept")
	}
}

// A cancel can be asked for after the reconciler has found that nobody did, and
// before it records the end. It says so in the log between the two.
func TestReconcileHonoursACancelThatComesLate(t *testing.T) {
	for name, tt := range map[string]struct {
		asked bool
		want  State
	}{
		"asked late": {true, StateCancelled},
		"not asked":  {false, StateInterrupted},
	} {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t)
			id := started(t, m, queue, StateRunning)
			queue.set(id, pueue.StateDone)
			m.logf = func(string, ...any) {
				if tt.asked {
					askToCancel(t, m.store, id)
				}
			}
			if unfinished, err := m.reconcile(t.Context()); err != nil || unfinished {
				t.Errorf("reconcile() = %v, %v", unfinished, err)
			}
			wantState(t, m.store, id, tt.want)
		})
	}
}

func TestReconcileWithNothingToDoLeavesPueueAlone(t *testing.T) {
	m, queue := newManager(t)
	queue.down = true
	queue.before["status"] = func(string) { t.Error("asked for the status") }
	if wait := m.look(t.Context()); wait != 0 {
		t.Errorf("look() = %s, want 0", wait)
	}
	queue.wantCalls(t)
}

// pueued was stopped with one job running, one waiting, and one that was
// cancelled while it waited.
func TestJ6_AfterARestartOfPueued(t *testing.T) {
	m, queue := newManager(t)
	done := started(t, m, queue, StateRunning)
	setState(t, m.store, done, StateDone)
	ran := started(t, m, queue, StateRunning)
	waits := started(t, m, queue, StateQueued)
	cancelled := started(t, m, queue, StateQueued)
	setState(t, m.store, cancelled, StateCancelled)
	queue.set(ran, pueue.StateDone)
	queue.set(done, pueue.StateDone)
	queue.set("deleted", pueue.StateDone)
	queue.set("deleted-but-running", pueue.StateRunning)
	queue.set("../no-job", pueue.StateDone)
	queue.down, queue.paused = true, true

	if unfinished, err := m.reconcile(t.Context()); err != nil || !unfinished {
		t.Errorf("reconcile() = %v, %v", unfinished, err)
	}
	queue.wantCalls(t, "ensure", "remove", "remove", "start arcanum")
	wantState(t, m.store, ran, StateInterrupted)
	wantState(t, m.store, waits, StateQueued)
	for id, want := range map[string]bool{
		// Their output is in the log of the task.
		ran: true, done: true, waits: true, "deleted-but-running": true, "../no-job": true,
		cancelled: false, "deleted": false,
	} {
		if queue.has(id) != want {
			t.Errorf("task of %q kept = %v, want %v", id, !want, want)
		}
	}
	if queue.paused {
		t.Error("the group is still paused")
	}
}

// The group of the agents comes back paused as that of the commands does, and only
// a group in which a task waits is started.
func TestJ6_TheGroupOfTheAgentsIsStartedAgain(t *testing.T) {
	repo := t.TempDir()
	m, queue := newManager(t, repo)
	if _, err := m.Start(t.Context(), Spec{Kind: KindFix, RepoPath: repo, Input: fixRequestFor("main")}); err != nil {
		t.Fatal(err)
	}
	queue.calls, queue.paused = nil, true
	if unfinished, err := m.reconcile(t.Context()); err != nil || !unfinished {
		t.Errorf("reconcile() = %v, %v", unfinished, err)
	}
	queue.wantCalls(t, "start arcanum-agents")
}

func TestLookWhenPueueFails(t *testing.T) {
	m, queue := newManager(t)
	id := started(t, m, queue, StateRunning)
	queue.down, queue.broken = true, true
	if wait := m.look(t.Context()); wait != retryEvery {
		t.Errorf("look() = %s, want %s", wait, retryEvery)
	}
	wantState(t, m.store, id, StateRunning)
}

func TestStartGroupThatFails(t *testing.T) {
	m, queue := newManager(t)
	started(t, m, queue, StateQueued)
	queue.paused, queue.fail["start"] = true, errQueue
	if unfinished, err := m.reconcile(t.Context()); err != nil || !unfinished {
		t.Errorf("reconcile() = %v, %v", unfinished, err)
	}
}

func TestPruneRemovesTheTasksToo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, queue := newManager(t)
		old := started(t, m, queue, StateQueued)
		_, err := m.store.Update(old, func(rec *Record) error { rec.end(StateDone, time.Now()); return nil })
		if err != nil {
			t.Fatal(err)
		}
		queue.set(old, pueue.StateDone)
		m.look(t.Context())
		if _, err := m.store.Get(old); err != nil {
			t.Fatalf("a new job was removed: %v", err)
		}
		time.Sleep(keepFor + time.Hour)
		m.look(t.Context())
		if _, err := m.store.Get(old); !errors.Is(err, ErrNotFound) || queue.has(old) {
			t.Errorf("the old job is still there: %v, task %v", err, queue.has(old))
		}
	})
}

func TestWatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, queue := newManager(t)
		var asked atomic.Int32
		queue.before["status"] = func(string) { asked.Add(1) }
		ctx, cancel := context.WithCancel(t.Context())
		watching := make(chan struct{})
		go func() {
			defer close(watching)
			m.Watch(ctx)
		}()
		wantAsked := func(when string, want int32) {
			t.Helper()
			synctest.Wait()
			if got := asked.Swap(0); got != want {
				t.Errorf("%s: asked %d times, want %d", when, got, want)
			}
		}

		time.Sleep(time.Hour)
		wantAsked("without a job", 0)
		job, err := m.Start(t.Context(), commandSpec(""))
		if err != nil {
			t.Fatal(err)
		}
		wantAsked("at the start of a job", 1)
		time.Sleep(3*watchEvery + time.Second)
		wantAsked("while it is unfinished", 3)

		setState(t, m.store, job.ID, StateDone)
		if err := m.Changed(job.ID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Hour)
		wantAsked("once it is done", 0)

		cancel()
		<-watching
	})
}

func TestChanged(t *testing.T) {
	m, _ := newManager(t)
	for id, want := range map[string]error{"none": ErrNotFound, "../x": safepath.ErrInvalidName} {
		if err := m.Changed(id); !errors.Is(err, want) {
			t.Errorf("Changed(%q) = %v, want %v", id, err, want)
		}
	}
	if len(m.woken) != 0 {
		t.Error("Watch was woken")
	}
}
