package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/git"
)

// runnerOf is a Runner with what it said and whom it told.
type runnerOf struct {
	*Runner
	out  *bytes.Buffer
	told []string
}

func newRunner(t *testing.T, repos ...string) *runnerOf {
	t.Helper()
	r := &runnerOf{out: &bytes.Buffer{}}
	r.Runner = NewRunner(NewStoreWithDir(t.TempDir()),
		func() []string { return repos },
		func(ctx context.Context, id string) {
			if ctx.Err() != nil {
				t.Error("told the daemon with a context that has ended")
			}
			rec, err := r.store.Get(id)
			if err != nil {
				t.Error(err)
				return
			}
			r.told = append(r.told, string(rec.State))
		}, r.out)
	return r
}

// commandJob makes a queued job that runs script, which is a file, through git.
func commandJob(t *testing.T, store *Store, repo, script string) string {
	t.Helper()
	path := filepath.Join(repo, "script.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
	return commandRecord(t, store, repo, "git -c alias.x='!./script.sh' x")
}

func commandRecord(t *testing.T, store *Store, repo, command string) string {
	t.Helper()
	input, err := json.Marshal(CommandInput{Command: command})
	if err != nil {
		t.Fatal(err)
	}
	return mustCreate(t, store, Record{
		Job: Job{Kind: KindCommand, RepoID: git.PathToID(repo)}, RepoPath: repo, Input: input,
	}).ID
}

func TestRunCommand(t *testing.T) {
	tests := map[string]struct {
		script string
		want   State
		code   int
		output string
		told   []string
	}{
		"succeeds": {`echo "out $ARCANUM_REPO_PATH"; echo err >&2`, StateDone, 0, "out REPO\nerr\n", []string{"running", "done"}},
		// The program has said why, and arc adds nothing.
		"fails": {"echo no; exit 3", StateFailed, 3, "no\n", []string{"running", "failed"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			r := newRunner(t, repo)
			id := commandJob(t, r.store, repo, tt.script)
			if err := r.Run(t.Context(), id); (err == nil) != (tt.code == 0) {
				t.Errorf("Run() = %v", err)
			}
			rec := wantState(t, r.store, id, tt.want)
			if rec.ExitCode == nil || *rec.ExitCode != tt.code {
				t.Errorf("exit code = %v, want %d", rec.ExitCode, tt.code)
			}
			if rec.StartedAt.IsZero() || rec.Runner == nil || rec.Runner.PID != os.Getpid() || len(rec.Groups) != 1 {
				t.Errorf("record = %+v", rec)
			}
			if got := r.out.String(); got != strings.ReplaceAll(tt.output, "REPO", repo) {
				t.Errorf("output = %q, want %q", got, tt.output)
			}
			if !slices.Equal(r.told, tt.told) {
				t.Errorf("told %q, want %q", r.told, tt.told)
			}
		})
	}
}

func TestRunWithoutARepository(t *testing.T) {
	r := newRunner(t)
	input := json.RawMessage(`{"command":"git -c alias.x='!echo $ARCANUM_REPO_PATH' x"}`)
	id := mustCreate(t, r.store, Record{Job: Job{Kind: KindCommand}, Input: input}).ID
	if err := r.Run(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	wantState(t, r.store, id, StateDone)
	if got := strings.TrimSpace(r.out.String()); got != os.TempDir() {
		t.Errorf("ran in %q, want %q", got, os.TempDir())
	}
}

// The file of a job can have been changed, or its repository dropped, since it
// was made.
func TestJ3_TheRunnerChecksTheJobAgain(t *testing.T) {
	repo := t.TempDir()
	command := json.RawMessage(`{"command":"git status"}`)
	tests := map[string]Record{
		"another kind":          {Job: Job{Kind: "other"}, Input: command},
		"another command":       {Job: Job{Kind: KindCommand}, Input: json.RawMessage(`{"command":"touch pwned"}`)},
		"input that is not one": {Job: Job{Kind: KindCommand}, Input: json.RawMessage(`7`)},
		"another repository":    {Job: Job{Kind: KindCommand, RepoID: git.PathToID("/x")}, RepoPath: "/x", Input: command},
		"the path for no repository": {
			Job: Job{Kind: KindCommand, RepoID: git.PathToID("/tmp")}, RepoPath: "/tmp", Input: command,
		},
		"out of a repository": {
			Job: Job{Kind: KindCommand, RepoID: git.PathToID(repo + "/..")}, RepoPath: repo + "/..", Input: command,
		},
		"the id of another": {Job: Job{Kind: KindCommand, RepoID: "x"}, RepoPath: repo, Input: command},
		"no id":             {Job: Job{Kind: KindCommand}, RepoPath: repo, Input: command},
	}
	for name, rec := range tests {
		t.Run(name, func(t *testing.T) {
			r := newRunner(t, repo)
			id := mustCreate(t, r.store, rec).ID
			if err := r.Run(t.Context(), id); err == nil {
				t.Error("Run() succeeded")
			}
			if got := wantState(t, r.store, id, StateFailed); len(got.Groups) > 0 || got.ExitCode != nil {
				t.Errorf("record = %+v, want nothing started", got)
			}
			if !strings.HasPrefix(r.out.String(), "arc: ") {
				t.Errorf("output = %q, want the reason", r.out)
			}
		})
	}
}

func TestJ3_TheRunnerChecksTheLimitAgain(t *testing.T) {
	repo := t.TempDir()
	r := newRunner(t, repo)
	for range MaxCommandsPerRepo {
		setState(t, r.store, commandRecord(t, r.store, repo, gitStatus), StateRunning)
	}
	id := commandRecord(t, r.store, repo, "git --version")
	if err := r.Run(t.Context(), id); !errors.Is(err, ErrTooMany) {
		t.Errorf("Run() = %v, want ErrTooMany", err)
	}
	wantState(t, r.store, id, StateFailed)
}

func TestRunLeavesOtherJobsAlone(t *testing.T) {
	for _, state := range []State{StateRunning, StateCancelled, StateDone, StateInterrupted, "new"} {
		t.Run(string(state), func(t *testing.T) {
			repo := t.TempDir()
			r := newRunner(t, repo)
			id := commandJob(t, r.store, repo, "touch ran")
			setState(t, r.store, id, state)
			if err := r.Run(t.Context(), id); err == nil {
				t.Error("Run() succeeded")
			}
			if rec, err := r.store.Get(id); err != nil || rec.State != state {
				t.Errorf("job = %+v, %v", rec, err)
			}
			if _, err := os.Stat(filepath.Join(repo, "ran")); err == nil {
				t.Error("the command ran")
			}
			if len(r.told) > 0 {
				t.Errorf("told %q", r.told)
			}
		})
	}
	if err := newRunner(t).Run(t.Context(), "none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Run() = %v, want ErrNotFound", err)
	}
}

// askToCancel records a request to cancel a job, as Manager.Cancel does.
func askToCancel(t *testing.T, store *Store, id string) {
	t.Helper()
	_, err := store.Update(id, func(rec *Record) error { rec.CancelAskedAt = time.Now(); return nil })
	if err != nil {
		t.Error(err)
	}
}

// writes is an output that does something when it is written to.
type writes func()

func (w writes) Write(data []byte) (int, error) {
	w()
	return len(data), nil
}

func TestRunThatIsStopped(t *testing.T) {
	for name, tt := range map[string]struct {
		asked bool
		want  State
	}{
		"as asked":            {true, StateCancelled},
		"without being asked": {false, StateInterrupted},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRunner(t)
			input := json.RawMessage(`{"command":"git --version"}`)
			id := mustCreate(t, r.store, Record{Job: Job{Kind: KindCommand}, Input: input}).ID
			ctx, stop := context.WithCancel(t.Context())
			notify := r.notify
			r.notify = func(told context.Context, id string) {
				notify(told, id)
				if tt.asked {
					askToCancel(t, r.store, id)
				}
				stop()
			}
			if err := r.Run(ctx, id); !errors.Is(err, context.Canceled) {
				t.Errorf("Run() = %v, want context.Canceled", err)
			}
			wantState(t, r.store, id, tt.want)
		})
	}
}

// The request comes while the job runs, too late to stop it.
func TestRunThatFinishesAlthoughAskedToStop(t *testing.T) {
	for script, want := range map[string]State{"exit 0": StateDone, "exit 3": StateCancelled} {
		t.Run(script, func(t *testing.T) {
			repo := t.TempDir()
			r := newRunner(t, repo)
			id := commandJob(t, r.store, repo, script)
			notify := r.notify
			r.notify = func(ctx context.Context, id string) {
				notify(ctx, id)
				if rec, err := r.store.Get(id); err == nil && rec.State == StateRunning {
					askToCancel(t, r.store, id)
				}
			}
			_ = r.Run(t.Context(), id)
			wantState(t, r.store, id, want)
		})
	}
}

// A logout, or a cancel, signals this process and its programs at once, and a
// program that handles SIGTERM can exit with an error of its own before this
// process has heard of the signal. Here only the program gets one.
func TestRunWhoseProgramExitsFirst(t *testing.T) {
	const script = `trap 'exit 1' TERM; echo ready; kill -TERM $$; sleep 5`
	for name, tt := range map[string]struct {
		asked      bool
		want, step State
	}{
		"with a request": {true, StateCancelled, StateCancelled},
		"without one":    {false, StateFailed, StateFailed},
	} {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			r := newRunner(t, repo)
			id := commandJob(t, r.store, repo, script)
			r.Runner.out = writes(func() {
				if tt.asked {
					askToCancel(t, r.store, id)
				}
			})
			if err := r.Run(t.Context(), id); err == nil {
				t.Error("Run() succeeded")
			}
			rec := wantState(t, r.store, id, tt.want)
			if rec.ExitCode == nil || *rec.ExitCode != 1 {
				t.Errorf("exit code = %v, want 1", rec.ExitCode)
			}

			// The same for a step of a job.
			state := outcome(rec, errors.New("exit status 1"), false)
			if state != tt.step {
				t.Errorf("outcome of a step = %s, want %s", state, tt.step)
			}
		})
	}
}

// The request and its signal come after the job has failed, before that is
// recorded: what is printed about the failure is between the two. Whoever asked
// sees the job as cancelled.
func TestRunThatFailsAsItIsAskedToStop(t *testing.T) {
	r := newRunner(t)
	id := mustCreate(t, r.store, Record{Job: Job{Kind: "other"}}).ID
	ctx, stop := context.WithCancel(t.Context())
	r.Runner.out = writes(func() {
		askToCancel(t, r.store, id)
		stop()
	})
	if err := r.Run(ctx, id); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("Run() = %v, want ErrNotAllowed", err)
	}
	wantState(t, r.store, id, StateCancelled)
}

// The daemon can have given the job up while it ran, for one that was stuck.
func TestRunKeepsAnEndThatIsRecorded(t *testing.T) {
	repo := t.TempDir()
	r := newRunner(t, repo)
	id := commandRecord(t, r.store, repo, "git --version")
	notify := r.notify
	r.notify = func(ctx context.Context, id string) {
		notify(ctx, id)
		_, _ = r.store.Update(id, func(rec *Record) error {
			if !rec.State.Finished() {
				rec.end(StateInterrupted, time.Now())
			}
			return nil
		})
	}
	if err := r.Run(t.Context(), id); !errors.Is(err, ErrFinished) {
		t.Errorf("Run() = %v, want ErrFinished", err)
	}
	wantState(t, r.store, id, StateInterrupted)
}

func newRun(t *testing.T, r *runnerOf) *Run {
	t.Helper()
	rec := mustCreate(t, r.store, Record{Job: Job{Kind: KindCommand, State: StateRunning}})
	return &Run{runner: r.Runner, rec: rec}
}

func TestStep(t *testing.T) {
	r := newRunner(t)
	run := newRun(t, r)
	broken := errors.New("broken")
	ctx, cancel := context.WithCancel(t.Context())
	stop := func(context.Context) error { cancel(); return broken }
	steps := []struct {
		name string
		do   func(context.Context) error
		want State
	}{
		{"first", func(context.Context) error {
			if rec, err := r.store.Get(run.rec.ID); err != nil || rec.Steps[0].State != StateRunning {
				t.Errorf("during a step: %+v, %v", rec, err)
			}
			return nil
		}, StateDone},
		{"second", func(context.Context) error { return broken }, StateFailed},
		{"third", stop, StateInterrupted},
		{"fourth", func(ctx context.Context) error { askToCancel(t, r.store, run.rec.ID); return stop(ctx) }, StateCancelled},
	}
	for _, step := range steps {
		if err := run.Step(ctx, step.name, step.do); (err == nil) != (step.want == StateDone) {
			t.Errorf("Step(%s) = %v", step.name, err)
		}
	}
	rec, err := r.store.Get(run.rec.ID)
	if err != nil || len(rec.Steps) != len(steps) {
		t.Fatalf("job = %+v, %v", rec, err)
	}
	for i, step := range steps {
		got := rec.Steps[i]
		if got.Name != step.name || got.State != step.want || got.StartedAt.IsZero() || got.FinishedAt.IsZero() {
			t.Errorf("step %d = %+v, want %s %s", i, got, step.name, step.want)
		}
	}

	setState(t, r.store, run.rec.ID, StateInterrupted)
	err = run.Step(t.Context(), "late", func(context.Context) error { t.Error("ran a step of a job that ended"); return nil })
	if !errors.Is(err, ErrFinished) {
		t.Errorf("Step() = %v, want ErrFinished", err)
	}
}

// A program that is not on record would not be found if arc were killed.
func TestExecStopsWhatItCannotRecord(t *testing.T) {
	r := newRunner(t)
	run := newRun(t, r)
	setState(t, r.store, run.rec.ID, StateInterrupted)
	begin := time.Now()
	err := run.Exec(t.Context(), func(ctx context.Context) *boundedexec.Cmd {
		return boundedexec.Command(ctx, "sleep", "60")
	})
	if !errors.Is(err, ErrFinished) || time.Since(begin) > stopGrace {
		t.Errorf("Exec() = %v after %s", err, time.Since(begin))
	}
}

func TestExecOfAMissingProgram(t *testing.T) {
	run := newRun(t, newRunner(t))
	err := run.Exec(t.Context(), func(ctx context.Context) *boundedexec.Cmd {
		return boundedexec.Command(ctx, filepath.Join(t.TempDir(), "none"))
	})
	if err == nil || run.exitCode != nil {
		t.Errorf("Exec() = %v, exit code %v", err, run.exitCode)
	}
}

func TestStoppingFitsInTheGracePeriod(t *testing.T) {
	if 3*stopDelay >= stopGrace {
		t.Errorf("three steps of %s do not fit in %s", stopDelay, stopGrace)
	}
}
