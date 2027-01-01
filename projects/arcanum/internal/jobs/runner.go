package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"syscall"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/security"
)

// reportPrefix is before each error that the runner prints.
const reportPrefix = "arc: "

// Runner does the work of jobs in this process, which a task of pueue is.
type Runner struct {
	store     *Store
	tracked   Tracked
	cantrips  FindCantrip
	sessions  SessionCommand
	fixer     func() *security.Fixer
	notify    func(ctx context.Context, id string)
	out       io.Writer
	processes processTable
	now       func() time.Time
}

// NewRunner returns a Runner for the jobs in store. What the jobs print goes to
// out. notify is called after a job has started and after it has ended.
func NewRunner(store *Store, tracked Tracked, notify func(ctx context.Context, id string), out io.Writer) *Runner {
	return &Runner{
		store: store, tracked: tracked, notify: notify, out: out,
		processes: processTable{procDir}, now: time.Now,
	}
}

// UseCantrips has cantrip jobs find their cantrips with find. Without it there
// are none, and such a job fails.
func (r *Runner) UseCantrips(find FindCantrip) { r.cantrips = find }

// UseFixer has fix jobs run on the Fixer that make returns, which is asked for
// only when there is one to run. Without it such a job fails.
func (r *Runner) UseFixer(make func() *security.Fixer) { r.fixer = make }

// Run does the work of a queued job and records how it went. When ctx ends, what
// the job started is stopped, within stopGrace, and the job is cancelled if that
// was asked for and interrupted otherwise. It returns the error that the job
// ended with, and has said so in the output. A job that is not queued, such as
// one that was cancelled meanwhile, is left alone.
func (r *Runner) Run(ctx context.Context, id string) error {
	rec, err := r.claim(id)
	if err != nil {
		err = fmt.Errorf("not running job %q: %w", id, err)
		r.report(err)
		return err
	}
	// The daemon is told also when the job is being stopped.
	told := context.WithoutCancel(ctx)
	r.notify(told, id)

	run := &Run{runner: r, rec: rec}
	jobErr := run.work(ctx)
	// Asked at once: a signal that comes while the end is being recorded did not
	// stop the work.
	stopped := ctx.Err() != nil
	r.report(jobErr)
	_, err = r.store.Update(id, func(rec *Record) error {
		if rec.State.Finished() {
			return ErrFinished
		}
		rec.ExitCode = run.exitCode
		rec.end(outcome(rec, jobErr, stopped), r.now())
		return nil
	})
	if err != nil {
		err = fmt.Errorf("recording the end of the job: %w", err)
		r.report(err)
	}
	r.notify(told, id)
	return errors.Join(jobErr, err)
}

// claim marks a job as running in this process.
func (r *Runner) claim(id string) (*Record, error) {
	return r.store.Update(id, func(rec *Record) error {
		if rec.State != StateQueued {
			return fmt.Errorf("it is %s", rec.State)
		}
		self := r.processes.identify(os.Getpid())
		rec.State, rec.StartedAt, rec.Runner = StateRunning, r.now().UTC(), &self
		return nil
	})
}

// saidError is an error that is in the output already.
type saidError struct{ error }

// report writes err to the output, unless it is there already or only says that
// a program exited with an error, which the program has said itself.
func (r *Runner) report(err error) {
	var exit *exec.ExitError
	var said saidError
	if err == nil || errors.As(err, &said) || errors.As(err, &exit) && exit.Exited() {
		return
	}
	_, _ = fmt.Fprintf(r.out, reportPrefix+"%v\n", err)
}

// outcome is the state that the work of rec, or a step of it, ends in with err.
// stopped says that this process was told to stop before the work returned. Work
// that succeeded all the same is done. Work that did not, with a cancel asked
// for, is cancelled, also if this process has not heard its own signal yet: a
// program can end on that signal first. rec has to be the record as it is when
// the end is written. Without a request, work that failed on its own has failed.
func outcome(rec *Record, err error, stopped bool) State {
	switch {
	case err == nil:
		return StateDone
	case stopped || !rec.CancelAskedAt.IsZero():
		return rec.stoppedState()
	}
	return StateFailed
}

// Run is a job at work. It is what a kind has to record its progress and to
// start programs.
type Run struct {
	runner *Runner
	// rec is the job as it was when it started.
	rec      *Record
	exitCode *int
}

// work checks the job again, which may have been made long ago, and does it.
func (r *Run) work(ctx context.Context) error {
	k, err := allowedKind(r.rec, r.runner.tracked, r.runner.cantrips)
	if err != nil {
		return err
	}
	all, err := r.runner.store.List(Filter{})
	if err != nil {
		return err
	}
	running := func(state State) bool { return state == StateRunning }
	if err := k.checkLimit(r.rec, all, running); err != nil {
		return err
	}
	return k.run(ctx, r)
}

// dir is where the job works: in its repository, or in the directory for
// temporary files if it has none.
func (r *Run) dir() string {
	if r.rec.RepoPath == "" {
		return os.TempDir()
	}
	return r.rec.RepoPath
}

// Step does one part of the job, and records its start and its end.
func (r *Run) Step(ctx context.Context, name string, do func(ctx context.Context) error) error {
	step := 0
	err := r.update(func(rec *Record) {
		step = len(rec.Steps)
		rec.Steps = append(rec.Steps, Step{Name: name, State: StateRunning, StartedAt: r.runner.now().UTC()})
	})
	if err != nil {
		return err
	}
	stepErr := do(ctx)
	stopped := ctx.Err() != nil
	err = r.update(func(rec *Record) {
		rec.Steps[step].State = outcome(rec, stepErr, stopped)
		rec.Steps[step].FinishedAt = r.runner.now().UTC()
	})
	return errors.Join(stepErr, err)
}

// Exec runs the program that build returns, bound to the context it is given,
// and sends its output to that of the job. The program gets a process group of
// its own. That is recorded, so that it can be found if this process is killed.
// If a signal ended the program, Exec gives ctx a moment to end before it
// returns, so that the caller does not take a stop for a failure.
func (r *Run) Exec(ctx context.Context, build func(ctx context.Context) *boundedexec.Cmd) error {
	// stop ends the program only; ctx says whether the job is being stopped.
	programCtx, stop := context.WithCancel(ctx)
	defer stop()
	cmd := build(programCtx).TerminateFirst().KillGroup()
	cmd.WaitDelay = stopDelay
	cmd.Env = append(cmd.Environ(), jobIDVar+"="+r.rec.ID)
	cmd.Stdout, cmd.Stderr = r.runner.out, r.runner.out
	if err := cmd.Start(); err != nil {
		return err
	}
	leader := r.runner.processes.identify(cmd.Process.Pid)
	recordErr := r.update(func(rec *Record) { rec.Groups = append(rec.Groups, leader) })
	if recordErr != nil {
		// Nobody would find it if this process were killed.
		stop()
	}
	err := cmd.Wait()
	r.exitCode = exitCode(cmd.ProcessState)
	// A program that was stopped above got its signal from here.
	if recordErr == nil {
		awaitStop(ctx, err)
	}
	return errors.Join(recordErr, err)
}

// awaitStop waits up to signalLag for ctx to end, if err says that a signal
// ended a program. A logout or a reboot signals this process and its programs
// at once, and a program can be gone before ctx has heard of the signal.
func awaitStop(ctx context.Context, err error) {
	if !endedBySignal(err) {
		return
	}
	select {
	case <-ctx.Done():
	case <-time.After(signalLag):
	}
}

// stopSignals are those that tell a process to stop.
var stopSignals = []syscall.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM}

// endedBySignal reports whether a signal that stops a job ended a program, or
// one that it ran: a shell and git exit with 128 and the number of the signal.
func endedBySignal(err error) bool {
	if boundedexec.Signaled(err) {
		return true
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	return slices.Contains(stopSignals, syscall.Signal(exit.ExitCode()-signalExitBase))
}

// update changes the job's record, and fails if the job has ended.
func (r *Run) update(change func(*Record)) error {
	_, err := r.runner.store.Update(r.rec.ID, func(rec *Record) error {
		if rec.State.Finished() {
			return ErrFinished
		}
		change(rec)
		return nil
	})
	return err
}

// exitCode is nil for a program that a signal ended.
func exitCode(state *os.ProcessState) *int {
	if state == nil || !state.Exited() {
		return nil
	}
	code := state.ExitCode()
	return &code
}
