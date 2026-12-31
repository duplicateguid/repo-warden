//go:build unix

package jobs

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"testing/synctest"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

// signalScripts end as a program does that a logout or a reboot stops: by the
// signal, or with what a shell exits with for a program that the signal ended.
var signalScripts = []string{"kill -TERM $$", "exit 129", "exit 130", "exit 143"}

// execShell runs script as a program of the job. The program says that it has
// started, so that its end can be followed by what a test does to the runner.
func execShell(run *Run, script string) func(context.Context) error {
	return func(ctx context.Context) error {
		return run.Exec(ctx, func(ctx context.Context) *boundedexec.Cmd {
			return boundedexec.Command(ctx, "sh", "-c", "echo started; "+script)
		})
	}
}

// The signal of the runner can reach it after its program has ended of its own.
func TestStepWhoseProgramIsSignalledFirst(t *testing.T) {
	for _, script := range signalScripts {
		for _, want := range []State{StateInterrupted, StateCancelled, StateFailed} {
			t.Run(script+" "+string(want), func(t *testing.T) {
				r := newRunner(t)
				run := newRun(t, r)
				ctx, stop := context.WithCancel(t.Context())
				defer stop()
				r.Runner.out = writes(func() {
					if want == StateCancelled {
						askToCancel(t, r.store, run.rec.ID)
					}
					if want != StateFailed {
						time.AfterFunc(100*time.Millisecond, stop)
					}
				})
				if err := run.Step(ctx, "program", execShell(run, script)); err == nil {
					t.Error("Step() succeeded")
				}
				rec, err := r.store.Get(run.rec.ID)
				if err != nil || len(rec.Steps) != 1 || rec.Steps[0].State != want {
					t.Errorf("job = %+v, %v, want a step that is %s", rec, err, want)
				}
			})
		}
	}
}

func TestRunWhoseProgramIsSignalledFirst(t *testing.T) {
	for name, tt := range map[string]struct {
		asked, stopped bool
		want           State
	}{
		"and then the runner":     {false, true, StateInterrupted},
		"as a cancel was asked":   {true, true, StateCancelled},
		"and the runner does not": {false, false, StateFailed},
	} {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			r := newRunner(t, repo)
			id := commandJob(t, r.store, repo, "echo started; kill -TERM $$")
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			r.Runner.out = writes(func() {
				if tt.asked {
					askToCancel(t, r.store, id)
				}
				if tt.stopped {
					time.AfterFunc(100*time.Millisecond, stop)
				}
			})
			if err := r.Run(ctx, id); err == nil {
				t.Error("Run() succeeded")
			}
			wantState(t, r.store, id, tt.want)
		})
	}
}

// Only a program that a signal ended is worth waiting about.
func TestAwaitStop(t *testing.T) {
	end := func(script string) error {
		return exec.CommandContext(t.Context(), "sh", "-c", script).Run()
	}
	for name, tt := range map[string]struct {
		err       error
		stopAfter time.Duration
		want      time.Duration
	}{
		"success":                 {err: nil},
		"an ordinary failure":     {err: end("exit 3")},
		"no program":              {err: errors.New("none")},
		"signalled":               {err: end("kill -TERM $$"), want: signalLag},
		"killed":                  {err: end("kill -KILL $$"), want: signalLag},
		"a signalled child":       {err: end("exit 143"), want: signalLag},
		"signalled, then stopped": {err: end("exit 130"), stopAfter: signalLag / 10, want: signalLag / 10},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, stop := context.WithCancel(t.Context())
				defer stop()
				if tt.stopAfter > 0 {
					time.AfterFunc(tt.stopAfter, stop)
				}
				begin := time.Now()
				awaitStop(ctx, tt.err)
				if took := time.Since(begin); took != tt.want {
					t.Errorf("awaitStop(%v) took %s, want %s", tt.err, took, tt.want)
				}
			})
		})
	}
}

// A cancel ends the context first, and is not held up.
func TestAwaitStopOfAStoppedJob(t *testing.T) {
	err := exec.CommandContext(t.Context(), "sh", "-c", "kill -TERM $$").Run()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		stop()
		begin := time.Now()
		awaitStop(ctx, err)
		if took := time.Since(begin); took != 0 {
			t.Errorf("awaitStop() took %s", took)
		}
	})
}
