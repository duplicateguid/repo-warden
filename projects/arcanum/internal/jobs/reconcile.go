package jobs

import (
	"context"
	"errors"
	"slices"
	"time"

	"udit.ca/arcanum/internal/jobs/pueue"
)

const (
	// watchEvery is how often unfinished jobs are compared with their tasks.
	watchEvery = 5 * time.Second
	// retryEvery is that while pueue does not answer.
	retryEvery = time.Minute
	// addGrace is how long after a job was made its task may still be missing:
	// more than it takes to add one.
	addGrace = time.Minute

	// keepFor and keepCount are the finished jobs that are kept, with their
	// output.
	keepFor    = 14 * 24 * time.Hour
	keepCount  = 200
	pruneEvery = time.Hour
)

// Watch compares the unfinished jobs with their tasks until ctx ends: at once,
// when it is woken, and on a ticker for as long as a job is unfinished. With none
// it asks pueue only for the output of jobs that it saves, and to remove the tasks
// of those it prunes, which it does when it looks, at most once every pruneEvery.
// Call it once.
func (m *Manager) Watch(ctx context.Context) {
	for {
		var next <-chan time.Time
		if wait := m.look(ctx); wait > 0 {
			next = time.After(wait)
		}
		select {
		case <-ctx.Done():
			return
		case <-m.woken:
		case <-next:
		}
	}
}

// Wake has Watch look at the jobs now.
func (m *Manager) Wake() {
	select {
	case m.woken <- struct{}{}:
	default: // it will look already
	}
}

// Changed tells the Manager that the runner of a job has changed its record. It
// fails if there is no such job.
func (m *Manager) Changed(id string) error {
	if _, err := m.store.Get(id); err != nil {
		return err
	}
	m.Wake()
	return nil
}

// look does what is due and returns when to look again, zero for not before
// Watch is woken.
func (m *Manager) look(ctx context.Context) time.Duration {
	unfinished, err := m.reconcile(ctx)
	// After reconciling, which ends jobs too.
	unsaved := m.saveEnded(ctx)
	m.announce()
	// Last, so that a job is given to save before it goes.
	m.prune(ctx)
	switch {
	case err != nil:
		if ctx.Err() == nil {
			m.logf("looking after the jobs: %v", err)
		}
		return retryEvery
	case unfinished:
		return watchEvery
	case unsaved:
		return retryEvery
	}
	return 0
}

// saveEnded saves the jobs that have ended and are not saved yet, in the order in
// which they were made, and reports whether one could not be.
func (m *Manager) saveEnded(ctx context.Context) (unsaved bool) {
	if m.save == nil {
		return false
	}
	records, err := m.store.List(Filter{States: finishedStates})
	if err != nil {
		m.logf("looking for jobs to save: %v", err)
		return true
	}
	for _, rec := range slices.Backward(records) {
		if !m.saveJob(ctx, rec) {
			unsaved = true
		}
	}
	return unsaved
}

// saveJob saves a job that has ended, unless it is saved already, and reports
// whether it is. That it is saved is recorded afterwards: a daemon that stops in
// between has the next one save the job again, which save sees.
func (m *Manager) saveJob(ctx context.Context, rec *Record) bool {
	if rec.Saved || m.save == nil {
		return true
	}
	err := m.save(ctx, rec)
	if err == nil {
		_, err = m.store.Update(rec.ID, func(rec *Record) error {
			rec.Saved = true
			return nil
		})
		err = ignoreMissing(err)
	}
	if err != nil && ctx.Err() == nil {
		m.logf("job %s: saving it: %v", rec.ID, err)
	}
	return err == nil
}

// announce tells of the jobs that have ended and that nobody was told of, in the
// order in which they were made. That one is told is recorded first, so that
// one that cannot be recorded is not told again and again.
func (m *Manager) announce() {
	if m.onEnd == nil {
		return
	}
	records, err := m.store.List(Filter{States: finishedStates})
	if err != nil {
		m.logf("looking for jobs that ended: %v", err)
		return
	}
	for _, rec := range slices.Backward(records) {
		if rec.Announced {
			continue
		}
		told, err := m.store.Update(rec.ID, func(rec *Record) error {
			rec.Announced = true
			return nil
		})
		if err != nil {
			// Deleted meanwhile is not worth a word.
			if !errors.Is(err, ErrNotFound) {
				m.logf("job %s: %v", rec.ID, err)
			}
			continue
		}
		m.onEnd(told.Job)
	}
}

// prune removes old jobs and their tasks.
func (m *Manager) prune(ctx context.Context) {
	if m.now().Sub(m.pruned) < pruneEvery {
		return
	}
	m.pruned = m.now()
	removed, err := m.store.Prune(keepFor, keepCount)
	if err != nil {
		m.logf("removing old jobs: %v", err)
	}
	for _, id := range removed {
		m.logTaskError("removing", id, m.queue.Remove(ctx, id))
	}
}

// reconcile brings the unfinished jobs in line with their tasks, and reports
// whether any is left.
func (m *Manager) reconcile(ctx context.Context) (unfinished bool, err error) {
	// Read before the status, so that a job is not missed there only because it
	// is newer.
	jobs, err := m.unfinished()
	if err != nil || len(jobs) == 0 {
		return false, err
	}
	status, err := m.status(ctx)
	if err != nil {
		m.buryOrphans(ctx, jobs)
		return true, err
	}
	for _, rec := range jobs {
		if err := m.settle(ctx, rec, status); err != nil {
			return true, err
		}
	}
	m.clearTasks(ctx, status)
	m.startGroups(ctx, status)
	jobs, err = m.unfinished()
	return len(jobs) > 0, err
}

func (m *Manager) unfinished() ([]*Record, error) {
	return m.store.List(Filter{States: []State{StateQueued, StateRunning}})
}

// status asks the queue for its tasks, and starts it if it does not run: jobs
// that are unfinished need it.
func (m *Manager) status(ctx context.Context) (*pueue.Status, error) {
	if status, err := m.queue.Status(ctx); err == nil {
		return status, nil
	}
	m.setup.Lock()
	defer m.setup.Unlock()
	if err := m.ensure(ctx); err != nil {
		return nil, err
	}
	return m.queue.Status(ctx)
}

// buryOrphans ends the running jobs whose runner is known to be gone, which
// takes no queue to find out.
func (m *Manager) buryOrphans(ctx context.Context, jobs []*Record) {
	for _, rec := range jobs {
		if rec.State != StateRunning || rec.Runner == nil || !m.processes.gone(*rec.Runner) {
			continue
		}
		// It may have recorded an end on its way out.
		current, err := m.store.Get(rec.ID)
		if err != nil || current.State.Finished() {
			continue
		}
		m.logf("job %s ended without saying how", rec.ID)
		if err := m.bury(ctx, rec.ID); err != nil {
			m.logf("job %s: %v", rec.ID, err)
		}
	}
}

// settle ends an unfinished job that nobody else will: one that was cancelled
// and did not stop in time, and one whose task has ended or is gone without the
// runner having recorded an end.
func (m *Manager) settle(ctx context.Context, rec *Record, status *pueue.Status) error {
	if !rec.CancelAskedAt.IsZero() {
		if m.now().Before(rec.CancelAskedAt.Add(stopGrace)) {
			return nil
		}
		return m.finishCancel(ctx, rec.ID)
	}
	task, found := status.Task(rec.ID)
	if found && task.State != pueue.StateDone {
		return nil
	}
	if !found && rec.TaskID == nil && m.now().Before(rec.CreatedAt.Add(addGrace)) {
		return nil
	}
	// What the runner wrote before its task ended is in the file by now, and so
	// is a cancellation, which has its own time.
	current, err := m.store.Get(rec.ID)
	if err != nil {
		return ignoreMissing(err)
	}
	if current.State.Finished() || !current.CancelAskedAt.IsZero() {
		return nil
	}
	m.logf("job %s ended without saying how", rec.ID)
	return m.bury(ctx, rec.ID)
}

// clearTasks removes the tasks that have no use any more: those of jobs that
// were deleted, and those that wait although their job has ended. The task of a
// finished job stays, since its output goes with it.
func (m *Manager) clearTasks(ctx context.Context, status *pueue.Status) {
	for _, task := range status.Tasks {
		if task.State.Active() {
			continue
		}
		rec, err := m.store.Get(task.JobID)
		deleted := errors.Is(err, ErrNotFound)
		pointless := err == nil && rec.State.Finished() && task.State != pueue.StateDone
		if deleted || pointless {
			m.logTaskError("removing", task.JobID, m.queue.Remove(ctx, task.JobID))
		}
	}
}

// startGroups lets the groups go on in which a task waits: after pueued was
// stopped, it comes back with them paused.
func (m *Manager) startGroups(ctx context.Context, status *pueue.Status) {
	for _, group := range []pueue.Group{pueue.GroupCommands, pueue.GroupAgents} {
		if !status.Groups[group].Paused || !waits(status, group) {
			continue
		}
		if err := m.queue.StartGroup(ctx, group); err != nil {
			m.logf("starting group %s: %v", group, err)
		}
	}
}

func waits(status *pueue.Status, group pueue.Group) bool {
	for _, task := range status.Tasks {
		if task.Group == group && task.State == pueue.StateQueued {
			return true
		}
	}
	return false
}
