// Package rebaseassist runs the configured agent CLI on a rebase that a sync
// left stopped on a conflict (see git.KeepConflict), in the working tree of the
// repository, where the rebase is.
//
// One agent runs at a time, with a deadline. A Resolver does not look at what
// the agent made, and neither accepts nor rolls back a rebase: it hands the
// ended job to Settle, which does. The job is saved until Settle says that the
// rebase is dealt with, so that a restart of the process can still roll it back:
// see Recover.
//
// Entry points: New, Resolver.Start, Resolver.Recover, Resolver.Job,
// Resolver.Holds, Resolver.HoldsRepository, Resolver.Cancel and Resolver.Stop.
package rebaseassist

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

const (
	// dirName is where the jobs are saved, under the configuration directory.
	dirName = "rebase-assist"

	// defaultTimeout bounds the agent's work on one rebase.
	defaultTimeout = 15 * time.Minute
	// defaultWaitDelay is how long the agent has, once it was asked to stop,
	// before it is killed. Claude Code starts the shells of its tools in
	// sessions of their own, where stopping the agent's session does not reach
	// them, so only the agent itself can stop them.
	defaultWaitDelay = 10 * time.Second

	maxOutputLines = 200
)

var (
	// ErrBusy says that the repository has a job whose rebase is not dealt with.
	ErrBusy = errors.New("a rebase of this repository is already with an agent")
	// ErrStopped says that the Resolver takes no more jobs.
	ErrStopped = errors.New("not started: Arcanum is stopping or restarting")

	errCancelled = errors.New("cancelled by user")
	errCutOff    = errors.New("cut off by a restart of Arcanum")
	errShutDown  = errors.New("stopped because Arcanum was stopping or restarting")
)

// Settle accepts or rolls back the rebase of a job whose agent, and all of its
// process group, has ended. Only a job with StatusEnded has a result that can be
// accepted. It holds the repository while it does, waiting while that is busy,
// and reports any error of Accept or RollBack to the user: a branch that could
// not be rolled back is one that no sync touches.
//
// It returns true once that is done, whatever came of it, and false only when it
// could not try, such as when the repository cannot be held because the process
// is stopping. The job then stays saved, for Recover at the next start.
//
// ctx ends when the Resolver is stopped.
type Settle func(ctx context.Context, job Job) (settled bool)

// Options sets up a Resolver. Only Settle is required.
type Options struct {
	// Dir is where the jobs are saved. The default is in the configuration
	// directory.
	Dir string
	// Agent returns the CLI and model for a job. It is asked when the agent
	// starts, so that a change of the settings applies.
	Agent  func() Agent
	Settle Settle
	Logf   func(format string, args ...any)
}

// Resolver runs agents on kept rebases, one at a time.
type Resolver struct {
	store  store
	agent  func() Agent
	settle Settle
	logf   func(format string, args ...any)
	work   *background.Group // runs the jobs; its context ends them
	turn   chan struct{}     // taken while an agent runs

	timeout, waitDelay time.Duration

	mu   sync.Mutex
	jobs map[string]*entry // by repository ID
}

// New returns a Resolver, with the jobs that an earlier process saved and did
// not settle: Recover hands those on.
func New(o Options) *Resolver {
	r := &Resolver{
		agent: o.Agent, settle: o.Settle, logf: o.Logf,
		work: background.NewGroup(), turn: make(chan struct{}, 1),
		timeout: defaultTimeout, waitDelay: defaultWaitDelay,
		jobs: map[string]*entry{},
	}
	if r.logf == nil {
		r.logf = func(string, ...any) {
			// No logger was given.
		}
	}
	dir := o.Dir
	if dir == "" {
		dir = filepath.Join(config.ConfigDir(), dirName)
	}
	r.store = store{dir: dir, logf: r.logf}
	for _, saved := range r.store.load() {
		e := newEntry(saved.RepoID, saved.Kept, StatusStopped, saved.StartedAt)
		e.job.Error = errCutOff.Error()
		e.cutOff = true
		r.jobs[saved.RepoID] = e
	}
	return r
}

// Start hands a kept rebase to an agent, in the background. It fails, and has
// done nothing, when the repository has a job already, the Resolver is stopped
// or the job cannot be saved: the caller then rolls the rebase back.
func (r *Resolver) Start(kept *git.KeptRebase) error {
	id := git.PathToID(kept.RepoPath)

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.work.Context().Err() != nil {
		return ErrStopped
	}
	if e := r.jobs[id]; e != nil && !e.settled {
		return ErrBusy
	}

	e := newEntry(id, kept, StatusQueued, time.Now())
	if err := r.store.save(savedJob{RepoID: id, StartedAt: e.job.StartedAt, Kept: kept}); err != nil {
		return fmt.Errorf("saving the job: %w", err)
	}
	ctx, cancel := context.WithCancelCause(r.work.Context())
	e.cancel = cancel
	if !r.work.Go(func(context.Context) { r.run(ctx, e) }) {
		cancel(ErrStopped)
		r.store.delete(id)
		return ErrStopped
	}
	r.jobs[id] = e
	return nil
}

// Recover hands each job that a restart cut off to Settle, in the background,
// with StatusStopped, so that its rebase is rolled back. Call it once, after
// New.
func (r *Resolver) Recover() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.jobs {
		if e.cutOff && r.work.Go(func(context.Context) { r.handOn(e) }) {
			e.cutOff = false
		}
	}
}

// Job returns the job of a repository: the one at work or waiting, or the last
// one that ended.
func (r *Resolver) Job(repoID string) (Job, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.jobs[repoID]
	if e == nil {
		return Job{}, false
	}
	return e.snapshot(), true
}

// Holds reports whether the working tree at path has a job whose rebase is not
// dealt with: one that waits for an agent, has one or is to be settled. Such a
// working tree is not to be removed.
func (r *Resolver) Holds(path string) bool {
	path = git.CanonicalPath(path)
	return slices.ContainsFunc(r.held(), func(held string) bool {
		return git.CanonicalPath(held) == path
	})
}

// HoldsRepository is Holds for every working tree of the repository at repoPath.
func (r *Resolver) HoldsRepository(ctx context.Context, repoPath string) bool {
	repository := git.CanonicalRepoKey(ctx, repoPath)
	// Outside the mutex, for it runs git.
	return slices.ContainsFunc(r.held(), func(held string) bool {
		return git.CanonicalRepoKey(ctx, held) == repository
	})
}

// held returns the working trees of the jobs whose rebase is not dealt with.
func (r *Resolver) held() (paths []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.jobs {
		if !e.settled {
			paths = append(paths, e.job.Kept.RepoPath)
		}
	}
	return paths
}

// Cancel stops the agent of a repository's job, or takes the job out of the
// queue. It reports whether there was such a job. It does not wait: Settle is
// called with StatusStopped once the agent has ended.
func (r *Resolver) Cancel(repoID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.jobs[repoID]
	if e == nil || !e.job.Status.active() {
		return false
	}
	e.cancel(errCancelled)
	return true
}

// Stop stops the agents and starts no more. It does not wait: the channel it
// returns is closed once they, and the calls of Settle, have ended.
func (r *Resolver) Stop() (ended <-chan struct{}) {
	r.work.Stop(errShutDown)
	return r.work.Close()
}

// run is the life of a job: it waits for its turn, runs the agent and hands the
// job to Settle.
func (r *Resolver) run(ctx context.Context, e *entry) {
	defer e.cancel(nil)
	r.finish(ctx, e, r.takeTurn(ctx, e))
	r.handOn(e)
}

// takeTurn runs the agent of the job once no other agent runs. A job that is
// called off while it waits runs none, and neither does one whose rebase is no
// longer stopped: the user may have aborted it while it waited.
func (r *Resolver) takeTurn(ctx context.Context, e *entry) (err error) {
	select {
	case r.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-r.turn }()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// A panic here would end the daemon with the rebase still stopped.
	defer func() {
		if p := recover(); p != nil {
			r.logf("PANIC running the agent: %v\n%s", p, debug.Stack())
			err = fmt.Errorf("internal error (panic): %v", p)
		}
	}()
	stopped, err := e.job.Kept.Stopped(ctx)
	if err != nil || !stopped {
		return err
	}
	return r.runAgent(ctx, e, r.begin(e))
}

// begin marks the job as at work, and returns the agent that works on it.
func (r *Resolver) begin(e *entry) Agent {
	agent := r.resolveAgent()

	r.mu.Lock()
	defer r.mu.Unlock()
	e.job.Status, e.job.AgentCLI, e.job.Model = StatusResolving, agent.CLI, agent.Model
	r.logf("%s: %s (model: %s) is resolving the rebase of %s", e.job.RepoID, agent.CLI.Label(), agent.Model, e.job.Branch)
	return agent
}

func (r *Resolver) resolveAgent() Agent {
	var agent Agent
	if r.agent != nil {
		agent = r.agent()
	}
	agent.CLI = agentcli.Normalize(string(agent.CLI))
	agent.Model = agent.CLI.SanitizeModel(agent.Model)
	return agent
}

// finish sets the status that the job ends with. A job whose context has ended
// is stopped, whatever its agent made of that, so that a Cancel that reported
// true is never followed by a result to accept.
func (r *Resolver) finish(ctx context.Context, e *entry, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case ctx.Err() != nil:
		e.job.Status, e.job.Error = StatusStopped, context.Cause(ctx).Error()
	case err != nil:
		e.job.Status, e.job.Error = StatusFailed, err.Error()
	default:
		e.job.Status = StatusEnded
	}
	r.logf("%s: the job of %s %s %s", e.job.RepoID, e.job.Branch, e.job.Status, e.job.Error)
}

// handOn has Settle deal with the rebase of a job, and forgets the saved job
// once it has.
func (r *Resolver) handOn(e *entry) {
	r.mu.Lock()
	job := e.snapshot()
	r.mu.Unlock()

	if !r.trySettle(job) {
		r.logf("%s: the rebase of %s is left for the next start", job.RepoID, job.Branch)
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	// Under the lock, so that it cannot delete what a new job saves.
	r.store.delete(job.RepoID)
	e.settled = true
}

func (r *Resolver) trySettle(job Job) (settled bool) {
	defer func() {
		if p := recover(); p != nil {
			r.logf("PANIC settling the rebase of %s: %v\n%s", job.RepoID, p, debug.Stack())
			settled = false
		}
	}()
	return r.settle(r.work.Context(), job)
}
