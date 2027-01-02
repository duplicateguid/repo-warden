package jobs

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/jobs/pueue"
)

const gitStatus = "git status"

// newManager returns a Manager of an empty store, for the repositories given.
func newManager(t *testing.T, repos ...string) (*Manager, *fakeQueue) {
	t.Helper()
	queue := newFakeQueue()
	tracked := func() []string { return repos }
	return NewManager(NewStoreWithDir(t.TempDir()), queue, tracked, t.Logf), queue
}

func commandSpec(repo string) Spec {
	return Spec{Kind: KindCommand, RepoPath: repo, Label: gitStatus, Input: CommandInput{Command: gitStatus}}
}

// started makes a job that has a task, in state.
func started(t *testing.T, m *Manager, queue *fakeQueue, state State) string {
	t.Helper()
	job, err := m.Start(t.Context(), commandSpec(""))
	if err != nil {
		t.Fatal(err)
	}
	if state == StateRunning {
		setState(t, m.store, job.ID, StateRunning)
		queue.set(job.ID, pueue.StateRunning)
	}
	queue.mu.Lock()
	queue.calls = nil
	queue.mu.Unlock()
	return job.ID
}

func setState(t *testing.T, store *Store, id string, state State) {
	t.Helper()
	if _, err := store.Update(id, func(rec *Record) error { rec.State = state; return nil }); err != nil {
		t.Error(err)
	}
}

func wantState(t *testing.T, store *Store, id string, want State) *Record {
	t.Helper()
	rec, err := store.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if rec.State != want {
		t.Errorf("state = %s, want %s", rec.State, want)
	}
	if rec.State.Finished() == rec.FinishedAt.IsZero() {
		t.Errorf("a job that is %s finished at %v", rec.State, rec.FinishedAt)
	}
	return rec
}

func TestStart(t *testing.T) {
	repo := t.TempDir()
	m, queue := newManager(t, repo)
	job, err := m.Start(t.Context(), commandSpec(repo))
	if err != nil {
		t.Fatal(err)
	}
	queue.wantCalls(t, "ensure", "group", "add")
	rec := wantState(t, m.store, job.ID, StateQueued)
	if job.TaskID == nil || *job.TaskID != 0 || rec.TaskID == nil {
		t.Errorf("task = %v, want 0", job.TaskID)
	}
	if job.RepoID != git.PathToID(repo) || rec.RepoPath != repo || job.Label != gitStatus {
		t.Errorf("record = %+v", rec)
	}
	if string(rec.Input) != `{"command":"git status"}` {
		t.Errorf("input = %s", rec.Input)
	}
	if len(m.woken) != 1 {
		t.Error("Watch was not woken")
	}
}

func TestStartRefuses(t *testing.T) {
	repo := t.TempDir()
	gone := filepath.Join(repo, "gone")
	command := func(repo, command string) Spec {
		return Spec{Kind: KindCommand, RepoPath: repo, Input: CommandInput{Command: command}}
	}
	tests := map[string]Spec{
		"another kind":             {Kind: "other", Input: CommandInput{Command: gitStatus}},
		"another command":          command(repo, "rm -rf x"),
		"two commands":             command(repo, "git status; rm -rf x"),
		"no command":               {Kind: KindCommand, RepoPath: repo},
		"another repository":       command(t.TempDir(), gitStatus),
		"below a repository":       command(repo+"/.git", gitStatus),
		"dots to a repository":     command(repo+"/../"+filepath.Base(repo), gitStatus),
		"dots out of a repository": command(repo+"/..", gitStatus),
		"a repository that's gone": command(gone, gitStatus),
		"input that is not one":    {Kind: KindCommand, Input: 7},
		"input that is no JSON":    {Kind: KindCommand, Input: func() {}},
	}
	for name, spec := range tests {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t, repo, gone)
			if _, err := m.Start(t.Context(), spec); err == nil {
				t.Error("Start() succeeded")
			}
			queue.wantCalls(t)
			if all, err := m.store.List(Filter{}); err != nil || len(all) > 0 {
				t.Errorf("jobs = %v, %v", all, err)
			}
		})
	}
}

func TestStartLimitsEachRepository(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	m, _ := newManager(t, first, second)
	var mu sync.Mutex
	var ids []string
	var starting sync.WaitGroup
	for range 3 * MaxCommandsPerRepo {
		starting.Go(func() {
			job, err := m.Start(t.Context(), commandSpec(first))
			if err != nil {
				if !errors.Is(err, ErrTooMany) {
					t.Error(err)
				}
				return
			}
			mu.Lock()
			defer mu.Unlock()
			ids = append(ids, job.ID)
		})
	}
	starting.Wait()
	if len(ids) != MaxCommandsPerRepo {
		t.Fatalf("%d jobs were made at once, want %d", len(ids), MaxCommandsPerRepo)
	}
	for _, repo := range []string{second, ""} {
		if _, err := m.Start(t.Context(), commandSpec(repo)); err != nil {
			t.Errorf("Start() in %q = %v", repo, err)
		}
	}
	// Its place is free once a job has ended.
	setState(t, m.store, ids[0], StateDone)
	if _, err := m.Start(t.Context(), commandSpec(first)); err != nil {
		t.Errorf("Start() = %v", err)
	}
}

func TestStartWithoutQueue(t *testing.T) {
	for name, breaks := range map[string]func(*fakeQueue){
		"no pueue": func(q *fakeQueue) { q.broken = true },
		"no group": func(q *fakeQueue) { q.fail["group"] = errQueue },
	} {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t)
			breaks(queue)
			if _, err := m.Start(t.Context(), commandSpec("")); !errors.Is(err, errQueue) {
				t.Errorf("Start() = %v", err)
			}
			if all, _ := m.store.List(Filter{}); len(all) > 0 {
				t.Errorf("jobs = %v, want none", all)
			}
		})
	}
}

// A job whose task could not be added must not run later, in case it was.
func TestStartWhenAddFails(t *testing.T) {
	m, queue := newManager(t)
	queue.fail["add"] = errQueue
	if _, err := m.Start(t.Context(), commandSpec("")); !errors.Is(err, errQueue) {
		t.Errorf("Start() = %v", err)
	}
	all, err := m.store.List(Filter{})
	if err != nil || len(all) != 1 {
		t.Fatalf("jobs = %v, %v", all, err)
	}
	wantState(t, m.store, all[0].ID, StateFailed)

	// It was added, and is running already.
	queue.before["add"] = func(id string) { setState(t, m.store, id, StateRunning) }
	job, err := m.Start(t.Context(), commandSpec(""))
	if err != nil {
		t.Fatal(err)
	}
	wantState(t, m.store, job.ID, StateRunning)
}

func TestCancelQueued(t *testing.T) {
	m, queue := newManager(t)
	id := started(t, m, queue, StateQueued)
	// Its runner must find it cancelled if it starts before it is removed.
	queue.before["remove"] = func(id string) { wantState(t, m.store, id, StateCancelled) }
	if err := m.Cancel(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	queue.wantCalls(t, "remove")
	if queue.has(id) {
		t.Error("the task is still there")
	}
}

func TestCancelQueuedWithoutPueue(t *testing.T) {
	m, queue := newManager(t)
	id := started(t, m, queue, StateQueued)
	queue.down = true
	if err := m.Cancel(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	wantState(t, m.store, id, StateCancelled)
}

// The task starts between the change of the file and the removal.
func TestCancelQueuedThatStarts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, queue := newManager(t)
		id := started(t, m, queue, StateQueued)
		queue.before["remove"] = func(id string) { queue.set(id, pueue.StateRunning) }
		queue.before["terminate"] = func(id string) {
			go func() {
				time.Sleep(time.Second)
				queue.set(id, pueue.StateDone)
			}()
		}
		if err := m.Cancel(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		queue.wantCalls(t, "remove", "terminate")
		wantState(t, m.store, id, StateCancelled)
	})
}

func TestCancelRunning(t *testing.T) {
	tests := map[string]struct {
		// ends is what the runner writes once it is asked to stop, if anything.
		ends  State
		fail  error
		want  State
		calls []string
		took  time.Duration
	}{
		"stops":                     {ends: StateCancelled, want: StateCancelled, calls: []string{"terminate"}, took: 2 * time.Second},
		"was done just then":        {ends: StateDone, want: StateDone, calls: []string{"terminate"}, took: 2 * time.Second},
		"does not stop":             {want: StateCancelled, calls: []string{"terminate", "kill"}, took: stopGrace},
		"does not stop, with error": {fail: errQueue, want: StateCancelled, calls: []string{"terminate", "kill"}, took: stopGrace},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m, queue := newManager(t)
				id := started(t, m, queue, StateRunning)
				queue.fail["kill"] = tt.fail
				queue.before["terminate"] = func(id string) {
					if tt.ends == "" {
						return
					}
					go func() {
						time.Sleep(2 * time.Second)
						_, _ = m.store.Update(id, func(rec *Record) error { rec.end(tt.ends, time.Now()); return nil })
						queue.set(id, pueue.StateDone)
					}()
				}
				begin := time.Now()
				if err := m.Cancel(t.Context(), id); err != nil {
					t.Fatal(err)
				}
				if took := time.Since(begin); took < tt.took || took > tt.took+time.Second {
					t.Errorf("Cancel() took %s, want %s", took, tt.took)
				}
				wantState(t, m.store, id, tt.want)
				queue.wantCalls(t, tt.calls...)
			})
		})
	}
}

// A second signal would only hurt a runner that is stopping.
func TestCancelTwice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, queue := newManager(t)
		id := started(t, m, queue, StateRunning)
		var cancelling sync.WaitGroup
		for range 2 {
			cancelling.Go(func() {
				if err := m.Cancel(t.Context(), id); err != nil {
					t.Error(err)
				}
			})
		}
		begin := time.Now()
		cancelling.Wait()
		if took := time.Since(begin); took > stopGrace+time.Second {
			t.Errorf("took %s", took)
		}
		terminated := 0
		for _, call := range queue.calls {
			if call == "terminate" {
				terminated++
			}
		}
		if terminated != 1 {
			t.Errorf("calls = %q, want one terminate", queue.calls)
		}
		wantState(t, m.store, id, StateCancelled)
	})
}

func TestCancelOfAVanishedJobDoesNotWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, queue := newManager(t)
		id := started(t, m, queue, StateRunning)
		queue.set(id, pueue.StateDone)
		begin := time.Now()
		if err := m.Cancel(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(begin); took > time.Second {
			t.Errorf("took %s", took)
		}
		wantState(t, m.store, id, StateCancelled)
	})
}

func TestCancelRefuses(t *testing.T) {
	m, queue := newManager(t)
	id := started(t, m, queue, StateQueued)
	setState(t, m.store, id, StateDone)
	if err := m.Cancel(t.Context(), id); !errors.Is(err, ErrFinished) {
		t.Errorf("Cancel() = %v, want ErrFinished", err)
	}
	if err := m.Cancel(t.Context(), "none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Cancel() = %v, want ErrNotFound", err)
	}
	queue.wantCalls(t)
}

// The daemon stops while it cancels a job: the next one goes on.
func TestCancelIsFinishedByWatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, queue := newManager(t)
		id := started(t, m, queue, StateRunning)
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		if err := m.Cancel(ctx, id); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Cancel() = %v", err)
		}
		for range 2 {
			if unfinished, err := m.reconcile(t.Context()); err != nil || !unfinished {
				t.Fatalf("reconcile() = %v, %v", unfinished, err)
			}
			wantState(t, m.store, id, StateRunning)
			time.Sleep(3 * time.Second)
		}
		time.Sleep(stopGrace)
		if unfinished, err := m.reconcile(t.Context()); err != nil || unfinished {
			t.Fatalf("reconcile() = %v, %v", unfinished, err)
		}
		wantState(t, m.store, id, StateCancelled)
		queue.wantCalls(t, "terminate", "kill")
	})
}
