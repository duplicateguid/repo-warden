package jobs

import (
	"context"
	"errors"

	"udit.ca/arcanum/internal/jobs/pueue"
)

// Runtime says whether jobs can be run.
type Runtime struct {
	// Present says that pueue is installed, its client and its daemon.
	Present bool `json:"present"`
	// Version is that of the installed pueue, absent if there is none or it
	// cannot be told.
	Version string `json:"version,omitempty"`
	// Supported says that the installed version is one that jobs can run with.
	Supported bool `json:"-"`
	// Running says that Arcanum's own pueued answers. It is started when a job
	// first needs it, so it need not run for jobs to be possible.
	Running bool `json:"running"`
	// Reason is why jobs cannot be run, that they are switched off included, or why pueued does not run although it
	// was to be started. It is absent if nothing is known to be wrong.
	Reason string `json:"reason,omitempty"`
}

// Runtime reports on what runs jobs. It starts nothing.
func (m *Manager) Runtime(ctx context.Context) Runtime {
	version, err := m.queue.Installed(ctx)
	runtime := Runtime{
		Present:   !errors.Is(err, pueue.ErrNotInstalled),
		Version:   version,
		Supported: err == nil,
		Running:   m.queue.Running(ctx),
	}
	switch last := m.failure.Load(); {
	case err != nil:
		runtime.Reason = err.Error()
	case m.switchedOff():
		runtime.Reason = ErrSwitchedOff.Error()
	case !runtime.Running && last != nil:
		runtime.Reason = *last
	}
	return runtime
}

// List returns the jobs of a repository, by its id, or all jobs for an empty
// one, newest first. The list is empty rather than nil.
func (m *Manager) List(repoID string) ([]Job, error) {
	records, err := m.store.List(Filter{RepoID: repoID})
	if err != nil {
		return nil, err
	}
	jobs := make([]Job, 0, len(records))
	for _, rec := range records {
		jobs = append(jobs, rec.Job)
	}
	return jobs, nil
}

// Get returns the job with the given id. It fails as Store.Get does.
func (m *Manager) Get(id string) (*Job, error) {
	rec, err := m.store.Get(id)
	if err != nil {
		return nil, err
	}
	return &rec.Job, nil
}

// Delete saves a job that has ended, if Watch has not, and removes it, saved or
// not: its record, and then its task, with which its output goes. It fails with ErrNotFound if there is no such job, and
// with ErrUnfinished for one that has not ended.
func (m *Manager) Delete(ctx context.Context, id string) error {
	// A job that cannot be saved can still be removed.
	if rec, err := m.store.Get(id); err == nil && rec.State.Finished() {
		rec.Removing = true
		m.saveJob(ctx, rec)
		// A save that was cut short is not one that failed: the job stays.
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if err := m.store.deleteFinished(id); err != nil {
		return err
	}
	defer m.Wake()
	err := m.queue.Remove(ctx, id)
	if errors.Is(err, pueue.ErrRunning) {
		// The runner has recorded the end and is still on its way out.
		if _, waitErr := m.awaitEnd(ctx, id, m.now().Add(stopGrace)); waitErr == nil {
			err = m.queue.Remove(ctx, id)
		}
	}
	// A task that is left is removed by Watch, like that of any job that is gone.
	m.logTaskError("removing", id, err)
	return nil
}
