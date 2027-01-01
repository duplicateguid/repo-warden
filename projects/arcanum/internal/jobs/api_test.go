package jobs

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/jobs/pueue"
)

func TestRuntime(t *testing.T) {
	missing := fmt.Errorf("pueue: %w", pueue.ErrNotInstalled)
	unsupported := fmt.Errorf("pueue: %w", pueue.ErrUnsupportedVersion)
	for name, tt := range map[string]struct {
		installed error
		down      bool
		off       bool
		last      string
		want      Runtime
	}{
		"ready":         {want: Runtime{Present: true, Version: "4.0.5", Supported: true, Running: true}},
		"not installed": {installed: missing, down: true, want: Runtime{Reason: missing.Error()}},
		"wrong version": {installed: unsupported, down: true, want: Runtime{Present: true, Version: "4.0.5", Reason: unsupported.Error()}},
		"not started":   {down: true, want: Runtime{Present: true, Version: "4.0.5", Supported: true}},
		"did not start": {down: true, last: "broken", want: Runtime{Present: true, Version: "4.0.5", Supported: true, Reason: "broken"}},
		// What went wrong once says nothing about a pueued that answers.
		"started by hand": {last: "broken", want: Runtime{Present: true, Version: "4.0.5", Supported: true, Running: true}},
		"switched off":    {off: true, want: Runtime{Present: true, Version: "4.0.5", Supported: true, Running: true, Reason: ErrSwitchedOff.Error()}},
		"switched off, did not start": {
			off: true, down: true, last: "broken",
			want: Runtime{Present: true, Version: "4.0.5", Supported: true, Reason: ErrSwitchedOff.Error()},
		},
		// Switching jobs on would not help.
		"switched off, not installed": {off: true, installed: missing, down: true, want: Runtime{Reason: missing.Error()}},
	} {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t)
			queue.installed, queue.down = tt.installed, tt.down
			m.SwitchedBy(func() bool { return !tt.off })
			m.failure.Store(&tt.last)
			if got := m.Runtime(t.Context()); got != tt.want {
				t.Errorf("Runtime() = %+v, want %+v", got, tt.want)
			}
			queue.wantCalls(t) // nothing is started to find out
		})
	}
}

// Nothing was tried yet, which is not the same as a start that went well.
func TestRuntimeBeforeTheFirstStart(t *testing.T) {
	m, queue := newManager(t)
	queue.down = true
	want := Runtime{Present: true, Version: "4.0.5", Supported: true}
	if got := m.Runtime(t.Context()); got != want {
		t.Errorf("Runtime() = %+v, want %+v", got, want)
	}
}

// Switched off, no new job is made, and those that there are can be ended.
func TestSwitchedOffRefusesOnlyNewJobs(t *testing.T) {
	m, queue := newManager(t)
	id := started(t, m, queue, StateQueued)
	on := false
	m.SwitchedBy(func() bool { return on })
	_, err := m.Start(t.Context(), commandSpec(""))
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, ErrSwitchedOff) {
		t.Errorf("Start() = %v, want ErrUnavailable and ErrSwitchedOff", err)
	}
	if err := m.Ready(t.Context(), KindCommand); !errors.Is(err, ErrSwitchedOff) {
		t.Errorf("Ready() = %v, want ErrSwitchedOff", err)
	}
	queue.wantCalls(t)
	if err := m.Cancel(t.Context(), id); err != nil {
		t.Errorf("Cancel() = %v", err)
	}
	if err := m.Delete(t.Context(), id); err != nil {
		t.Errorf("Delete() = %v", err)
	}
	on = true
	if _, err := m.Start(t.Context(), commandSpec("")); err != nil {
		t.Errorf("Start() = %v once they are on again", err)
	}
}

func TestRuntimeSaysWhyTheQueueDidNotStart(t *testing.T) {
	m, queue := newManager(t)
	queue.down, queue.broken = true, true
	if _, err := m.Start(t.Context(), commandSpec("")); err == nil {
		t.Fatal("Start() succeeded")
	}
	if got := m.Runtime(t.Context()); got.Reason != errQueue.Error() {
		t.Errorf("Runtime() = %+v", got)
	}
	// A start that was given up says nothing about pueue.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	queue.broken = false
	if _, err := m.status(ctx); err != nil {
		t.Fatal(err)
	}
	queue.down = true
	if got := m.Runtime(t.Context()); got.Reason != errQueue.Error() {
		t.Errorf("Runtime() = %+v after a start that was given up", got)
	}
}

func TestListAndGet(t *testing.T) {
	repo := t.TempDir()
	m, _ := newManager(t, repo)
	if all, err := m.List(""); err != nil || all == nil || len(all) != 0 {
		t.Errorf("List() = %#v, %v; want an empty list", all, err)
	}
	inRepo, err := m.Start(t.Context(), commandSpec(repo))
	if err != nil {
		t.Fatal(err)
	}
	other, err := m.Start(t.Context(), commandSpec(""))
	if err != nil {
		t.Fatal(err)
	}
	for filter, want := range map[string][]string{
		"":                 {other.ID, inRepo.ID},
		git.PathToID(repo): {inRepo.ID},
		"another":          {},
	} {
		list, err := m.List(filter)
		if err != nil || len(list) != len(want) {
			t.Fatalf("List(%q) = %v, %v", filter, list, err)
		}
		for i, job := range list {
			if job.ID != want[i] {
				t.Errorf("List(%q)[%d] = %s, want %s", filter, i, job.ID, want[i])
			}
		}
	}
	if job, err := m.Get(inRepo.ID); err != nil || job.Label != gitStatus {
		t.Errorf("Get() = %+v, %v", job, err)
	}
	if _, err := m.Get("none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get() = %v, want ErrNotFound", err)
	}
}

func TestDeleteAJob(t *testing.T) {
	for name, tt := range map[string]struct {
		state State
		task  pueue.State
		want  error
		kept  bool
	}{
		"ended":            {StateDone, pueue.StateDone, nil, false},
		"waiting":          {StateQueued, pueue.StateQueued, ErrUnfinished, true},
		"running":          {StateRunning, pueue.StateRunning, ErrUnfinished, true},
		"ended, no pueued": {StateFailed, "", nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t)
			id := started(t, m, queue, StateQueued)
			setState(t, m.store, id, tt.state)
			if tt.task == "" {
				queue.down = true
			} else {
				queue.set(id, tt.task)
			}
			if err := m.Delete(t.Context(), id); !errors.Is(err, tt.want) {
				t.Errorf("Delete() = %v, want %v", err, tt.want)
			}
			_, err := m.store.Get(id)
			if errors.Is(err, ErrNotFound) == tt.kept {
				t.Errorf("record kept = %t, want %t", err == nil, tt.kept)
			}
			if has := queue.has(id); tt.task != "" && has != tt.kept {
				t.Errorf("task kept = %t, want %t", has, tt.kept)
			}
		})
	}
}

func TestDeleteRefuses(t *testing.T) {
	m, queue := newManager(t)
	for _, id := range []string{"none", "../none"} {
		if err := m.Delete(t.Context(), id); err == nil {
			t.Errorf("Delete(%q) succeeded", id)
		}
	}
	queue.wantCalls(t)
}

// The runner has recorded the end and has not exited yet.
func TestDeleteWaitsForTheTaskToEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, queue := newManager(t)
		id := started(t, m, queue, StateRunning)
		setState(t, m.store, id, StateDone)
		go func() {
			time.Sleep(time.Second)
			queue.set(id, pueue.StateDone)
		}()
		if err := m.Delete(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		if queue.has(id) {
			t.Error("the task was not removed")
		}
		queue.wantCalls(t, "remove", "remove")
	})
}
