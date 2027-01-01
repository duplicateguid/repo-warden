package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/jobs/pueue"
)

// cancelPoll is how often a job that is being cancelled is looked at.
const cancelPoll = 200 * time.Millisecond

// Queue is what runs the tasks of jobs: a pueue.Client, but for tests. The tasks
// are named by the id of their job.
type Queue interface {
	Ensure(ctx context.Context) error
	EnsureGroup(ctx context.Context, group pueue.Group, parallel int) error
	StartGroup(ctx context.Context, group pueue.Group) error
	Status(ctx context.Context) (*pueue.Status, error)
	Add(ctx context.Context, group pueue.Group, id string) (int, error)
	Terminate(ctx context.Context, id string) error
	Kill(ctx context.Context, id string) error
	Remove(ctx context.Context, id string) error
	OpenLog(ctx context.Context, id string, offset int64) (io.ReadSeekCloser, error)
	Installed(ctx context.Context) (string, error)
	Running(ctx context.Context) bool
}

// Manager is the daemon's side of jobs: it starts, cancels and watches them. It
// does none of their work, so that they do not need it.
type Manager struct {
	store    *Store
	queue    Queue
	tracked  Tracked
	cantrips FindCantrip
	// enabled is nil when jobs cannot be switched off: see SwitchedBy.
	enabled   func() bool
	logf      func(format string, args ...any)
	processes processTable
	now       func() time.Time

	// setup is held while the queue is started and its groups are made, which
	// two callers cannot do at once.
	setup sync.Mutex
	// failure is why the queue could not be started the last time it was tried,
	// empty if it could.
	failure atomic.Pointer[string]
	// save keeps what is to be kept of a job that has ended: see SaveEnded.
	save func(ctx context.Context, rec *Record) error
	// onEnd is told of each job that has ended, by Watch.
	onEnd func(Job)
	// woken holds one signal for Watch.
	woken chan struct{}
	// pruned is when Watch last removed old jobs.
	pruned time.Time
}

// NewManager returns the Manager of the jobs in store.
func NewManager(store *Store, queue Queue, tracked Tracked, logf func(format string, args ...any)) *Manager {
	return &Manager{
		store: store, queue: queue, tracked: tracked, logf: logf,
		processes: processTable{procDir}, now: time.Now,
		woken: make(chan struct{}, 1),
	}
}

// OnEnd has Watch tell of each job that has ended, once, those that ended while
// no daemon ran included. Call it before Watch.
func (m *Manager) OnEnd(tell func(Job)) { m.onEnd = tell }

// UseCantrips has cantrip jobs find their cantrips with find. Without it there
// are none, and no such job can be made. Call it before Start.
func (m *Manager) UseCantrips(find FindCantrip) { m.cantrips = find }

// SwitchedBy has new jobs refused while enabled returns false. Those that there
// are go on, and can still be read, cancelled and deleted. Call it before Start.
func (m *Manager) SwitchedBy(enabled func() bool) { m.enabled = enabled }

func (m *Manager) switchedOff() bool { return m.enabled != nil && !m.enabled() }

// StartRuntime has the queue running, as the first job would.
func (m *Manager) StartRuntime(ctx context.Context) error {
	if m.switchedOff() {
		return ErrSwitchedOff
	}
	m.setup.Lock()
	defer m.setup.Unlock()
	return m.ensure(ctx)
}

// Ready has the queue ready for jobs of a kind, starting it if need be. It fails
// if such jobs cannot be run now, as without pueue or switched off, so that the caller can do
// the work another way without leaving a failed job behind.
func (m *Manager) Ready(ctx context.Context, of Kind) error {
	k, ok := kinds[of]
	if !ok {
		return fmt.Errorf("%w: no jobs of kind %q", ErrNotAllowed, of)
	}
	return m.prepare(ctx, k)
}

// SaveEnded has Watch give each job that has ended to save, before a job is
// pruned and also if it ended while no daemon ran, and again until save
// succeeds or the job is removed: one that is deleted or pruned while save fails
// is not saved. Delete calls it too, and save can have succeeded without that having been recorded: it
// has to tell that it has saved a job already, by its id. Call it before Watch.
func (m *Manager) SaveEnded(save func(ctx context.Context, rec *Record) error) { m.save = save }

// Spec is a job to be made.
type Spec struct {
	Kind Kind
	// RepoPath is the repository to work in, empty for none.
	RepoPath string
	Label    string
	// Input is what the kind reads, such as a CommandInput.
	Input any
	// Session is for a KindSession job only.
	Session *Session
}

// Start makes a job and queues it. It fails with ErrNotAllowed, ErrTooMany or
// ErrTooManyInAll for a job that may not run, with ErrUnavailable, before any job is made, if there
// is no pueue to run it or jobs are switched off, and otherwise when pueue does not take it. The job is
// then not run later either.
func (m *Manager) Start(ctx context.Context, spec Spec) (*Job, error) {
	input, err := json.Marshal(spec.Input)
	if err != nil {
		return nil, fmt.Errorf("the input of the job: %w", err)
	}
	rec := Record{Job: Job{Kind: spec.Kind, Label: spec.Label, Session: spec.Session}, RepoPath: spec.RepoPath, Input: input}
	if spec.RepoPath != "" {
		rec.RepoID = git.PathToID(spec.RepoPath)
	}
	k, err := allowedKind(&rec, m.tracked, m.cantrips)
	if err != nil {
		return nil, err
	}
	if err := m.prepare(ctx, k); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	made, err := m.store.createIf(rec, func(all []*Record) error {
		return k.checkLimit(&rec, all, func(state State) bool { return !state.Finished() })
	})
	if err != nil {
		return nil, err
	}
	defer m.Wake()
	return m.enqueue(ctx, k.group, made)
}

// prepare has the queue running, with the group of k.
func (m *Manager) prepare(ctx context.Context, k kind) error {
	if m.switchedOff() {
		return ErrSwitchedOff
	}
	m.setup.Lock()
	defer m.setup.Unlock()
	if err := m.ensure(ctx); err != nil {
		return err
	}
	return m.queue.EnsureGroup(ctx, k.group, k.parallel)
}

// ensure starts the queue if it does not run, and keeps why it could not for
// Runtime. m.setup is held.
func (m *Manager) ensure(ctx context.Context) error {
	err := m.queue.Ensure(ctx)
	if ctx.Err() == nil {
		reason := ""
		if err != nil {
			reason = err.Error()
		}
		m.failure.Store(&reason)
	}
	return err
}

// enqueue adds the task of a new job.
func (m *Manager) enqueue(ctx context.Context, group pueue.Group, made *Record) (*Job, error) {
	taskID, addErr := m.queue.Add(ctx, group, made.ID)
	rec, err := m.store.Update(made.ID, func(rec *Record) error {
		if addErr == nil {
			rec.TaskID = &taskID
			return nil
		}
		// The task may be there all the same. Its runner then finds that the job
		// has ended, unless it was faster than this.
		if rec.State != StateQueued {
			return nil
		}
		rec.end(StateFailed, m.now())
		return nil
	})
	if err != nil {
		return nil, errors.Join(addErr, err)
	}
	if addErr != nil && rec.State == StateFailed {
		return nil, fmt.Errorf("queueing the job: %w", addErr)
	}
	return &rec.Job, nil
}

// Cancel ends a job, and returns once it has. A job that waits is taken out of
// the queue. One that runs has stopGrace to stop what it started, and is then
// killed. It fails with ErrFinished for a job that has ended by itself.
//
// The file of the job says how it ended, and not pueue, which knows nothing of a
// task that it only sent a signal. If ctx ends first, Watch does the rest.
func (m *Manager) Cancel(ctx context.Context, id string) error {
	defer m.Wake()
	var waited, asked bool
	rec, err := m.store.Update(id, func(rec *Record) error {
		switch {
		case rec.State.Finished():
			return ErrFinished
		case rec.State == StateQueued:
			// Before its task is removed: if that starts first, it does nothing.
			waited = true
			rec.end(StateCancelled, m.now())
		case rec.CancelAskedAt.IsZero():
			rec.CancelAskedAt = m.now().UTC()
		default:
			asked = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	deadline := rec.CancelAskedAt.Add(stopGrace)
	if waited {
		err := m.queue.Remove(ctx, id)
		if !errors.Is(err, pueue.ErrRunning) {
			m.logTaskError("removing", id, err)
			return nil
		}
		deadline = m.now().Add(stopGrace)
	}
	if !asked {
		err := m.queue.Terminate(ctx, id)
		m.logTaskError("stopping", id, err)
		if notRunning(err) {
			deadline = m.now() // nothing is left that would end the job
		}
	}
	if ended, err := m.awaitEnd(ctx, id, deadline); ended || err != nil {
		return err
	}
	return m.finishCancel(ctx, id)
}

// awaitEnd waits until deadline for a job and its task to end, and reports
// whether they did.
func (m *Manager) awaitEnd(ctx context.Context, id string, deadline time.Time) (bool, error) {
	ticker := time.NewTicker(cancelPoll)
	defer ticker.Stop()
	for {
		if m.ended(ctx, id) {
			return true, nil
		}
		if !m.now().Before(deadline) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-ticker.C:
		}
	}
}

// ended reports whether a job has ended, and its task with it.
func (m *Manager) ended(ctx context.Context, id string) bool {
	rec, err := m.store.Get(id)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return false
	}
	if err == nil && !rec.State.Finished() {
		return false
	}
	status, err := m.queue.Status(ctx)
	if err != nil {
		return false
	}
	task, found := status.Task(id)
	return !found || !task.State.Active()
}

// finishCancel ends a job that did not stop when it was asked to.
func (m *Manager) finishCancel(ctx context.Context, id string) error {
	m.logTaskError("killing", id, m.queue.Kill(ctx, id))
	return m.bury(ctx, id)
}

// bury records the end of a job whose runner cannot any more: cancelled if that
// was asked for, and interrupted otherwise. First it stops what is left of the
// job, so that a job that is said to have ended has.
func (m *Manager) bury(ctx context.Context, id string) error {
	if err := m.stopSurvivors(ctx, id); err != nil {
		return err
	}
	if err := removeSocket(id); err != nil {
		m.logf("job %s: %v", id, err)
	}
	_, err := m.store.Update(id, func(rec *Record) error {
		if rec.State.Finished() {
			return ErrFinished
		}
		rec.end(rec.stoppedState(), m.now())
		return nil
	})
	if errors.Is(err, ErrFinished) || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// stopSurvivors stops the runner of a job and what it started. It fails only if
// ctx ends or the job cannot be read: a process that cannot be killed must not
// keep the job from ending.
func (m *Manager) stopSurvivors(ctx context.Context, id string) error {
	rec, err := m.store.Get(id)
	if err != nil {
		return ignoreMissing(err)
	}
	if rec.Runner != nil {
		if err := m.processes.killProcess(ctx, *rec.Runner); err != nil {
			m.logf("job %s: %v", id, err)
		}
	}
	// Again, since the runner may have started something until then.
	if rec, err = m.store.Get(id); err != nil {
		return ignoreMissing(err)
	}
	for _, leader := range rec.Groups {
		if left := m.processes.survivors(leader, id); len(left) > 0 {
			m.logf("job %s: stopping what is left of it: processes %v", id, left)
		}
		if err := m.processes.stopGroup(ctx, leader, id); err != nil {
			m.logf("job %s: %v", id, err)
		}
	}
	return ctx.Err()
}

func ignoreMissing(err error) error {
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// logTaskError logs why something could not be done to the task of a job. That
// there is no such task, or that it does not run, is no news.
func (m *Manager) logTaskError(doing, id string, err error) {
	if err != nil && !notRunning(err) {
		m.logf("job %s: %s its task: %v", id, doing, err)
	}
}

func notRunning(err error) bool {
	return errors.Is(err, pueue.ErrNoTask) || errors.Is(err, pueue.ErrNotRunning)
}
