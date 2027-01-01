//go:build unix

package boundedexec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	// returnBudget is far above DefaultWaitDelay and far below the time the
	// scripts sleep, so a call that takes longer was not bounded.
	returnBudget = 20 * time.Second
	shortDelay   = 100 * time.Millisecond
	// lingeringChild exits at once and leaves a child holding its output, which
	// a context alone does not get past.
	lingeringChild = "echo done; sleep 60 &"
	shell          = "/bin/sh"
)

// within fails instead of hanging when call is not bounded.
func within(t *testing.T, call func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- call() }()
	select {
	case err := <-done:
		return err
	case <-time.After(returnBudget):
		t.Fatalf("the command was still running after %s", returnBudget)
		return nil
	}
}

func timeout(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

func canceled(*testing.T) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestCommandSetsTheBound(t *testing.T) {
	cmd := Command(context.Background(), "tool", "a", "b")
	if cmd.WaitDelay != DefaultWaitDelay {
		t.Errorf("WaitDelay = %v, want %v", cmd.WaitDelay, DefaultWaitDelay)
	}
	if cmd.Cancel == nil {
		t.Error("Cancel is not set")
	}
	if got := strings.Join(cmd.Args, " "); got != "tool a b" {
		t.Errorf("Args = %q", got)
	}
}

// TestEveryWayToRunIsBounded runs each script through each method, since a
// method that is not overridden would silently be the one of exec.Cmd.
func TestEveryWayToRunIsBounded(t *testing.T) {
	methods := map[string]func(*Cmd) error{
		"Run":            (*Cmd).Run,
		"Output":         func(c *Cmd) error { _, err := c.Output(); return err },
		"CombinedOutput": func(c *Cmd) error { _, err := c.CombinedOutput(); return err },
		"Start and Wait": func(c *Cmd) error {
			if err := c.Start(); err != nil {
				return err
			}
			return c.Wait()
		},
	}
	live := func(*testing.T) context.Context { return context.Background() }
	cases := []struct {
		name   string
		script string
		ctx    func(*testing.T) context.Context
		want   error
	}{
		{name: "success", script: "echo done", ctx: live},
		{name: "success with a lingering child", script: lingeringChild, ctx: live},
		{name: "a deadline passes", script: "sleep 60", want: context.DeadlineExceeded,
			ctx: func(t *testing.T) context.Context { return timeout(t, 200*time.Millisecond) }},
		{name: "a deadline passes with a child on the output", script: "sleep 60 & wait", want: context.DeadlineExceeded,
			ctx: func(t *testing.T) context.Context { return timeout(t, 200*time.Millisecond) }},
		{name: "already canceled", script: "echo done", want: context.Canceled, ctx: canceled},
	}
	for _, tc := range cases {
		for name, run := range methods {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				t.Parallel()
				cmd := Command(tc.ctx(t), shell, "-c", tc.script)
				cmd.WaitDelay = shortDelay
				if cmd.Stdout == nil && (name == "Run" || name == "Start and Wait") {
					// Something that is not a file, so that os/exec needs a pipe.
					cmd.Stdout = &strings.Builder{}
				}
				err := within(t, func() error { return run(cmd) })
				if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
					t.Fatalf("error = %v, want %v", err, tc.want)
				}
			})
		}
	}
}

func TestOutputIsKept(t *testing.T) {
	cmd := Command(context.Background(), shell, "-c", lingeringChild)
	cmd.WaitDelay = shortDelay
	out, err := cmd.Output()
	if err != nil || string(out) != "done\n" {
		t.Fatalf("Output() = %q, %v", out, err)
	}

	out, err = Command(context.Background(), shell, "-c", "echo why >&2; exit 3").CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("error = %v, want exit status 3", err)
	}
	if string(out) != "why\n" {
		t.Errorf("CombinedOutput() = %q, want what the command said", out)
	}
	if Interrupted(err) {
		t.Error("Interrupted() is true of a command that failed by itself")
	}
}

func TestStartingFails(t *testing.T) {
	err := Command(context.Background(), filepath.Join(t.TempDir(), "gone")).Run()
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("error = %v, want not exist", err)
	}
	err = Command(canceled(t), "gone").KillGroup().Run()
	if !Interrupted(err) {
		t.Fatalf("error = %v, want an interruption", err)
	}
}

// waitForFile returns the content of the file once a script has written it.
func waitForFile(t *testing.T, path string) string {
	t.Helper()
	for deadline := time.Now().Add(returnBudget); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if content, err := os.ReadFile(path); err == nil && strings.HasSuffix(string(content), "\n") {
			return strings.TrimSpace(string(content))
		}
	}
	t.Fatalf("%s was not written", path)
	return ""
}

func TestTerminateFirst(t *testing.T) {
	tests := []struct {
		name     string
		first    bool
		wantDone bool
	}{
		{name: "lets the command clean up", first: true, wantDone: true},
		{name: "is not the default"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			ready, cleaned := filepath.Join(dir, "ready"), filepath.Join(dir, "cleaned")
			script := fmt.Sprintf("trap 'echo x > %q; exit 0' TERM; echo x > %q; while :; do sleep 0.05; done", cleaned, ready)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cmd := Command(ctx, shell, "-c", script)
			if tt.first {
				cmd.TerminateFirst()
			}
			err := within(t, func() error {
				if err := cmd.Start(); err != nil {
					return err
				}
				waitForFile(t, ready)
				cancel()
				return cmd.Wait()
			})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want canceled even when the command exits 0", err)
			}
			if _, err := os.Stat(cleaned); (err == nil) != tt.wantDone {
				t.Errorf("cleaned up = %v, want %v", err == nil, tt.wantDone)
			}
		})
	}
}

// TestKillGroup checks what becomes of a child that ignores the request to
// stop.
func TestKillGroup(t *testing.T) {
	tests := []struct {
		name      string
		option    func(*Cmd)
		wantAlive bool
	}{
		{name: "killed", option: func(c *Cmd) { c.KillGroup() }},
		{name: "asked first", option: func(c *Cmd) { c.KillGroup().TerminateFirst() }},
		{name: "not in a group", option: func(*Cmd) {}, wantAlive: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pidFile := filepath.Join(t.TempDir(), "pid")
			script := fmt.Sprintf("(trap '' TERM; exec sleep 60) & echo $! > %q; wait", pidFile)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cmd := Command(ctx, shell, "-c", script)
			cmd.WaitDelay = shortDelay
			tt.option(cmd)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			pid, err := strconv.Atoi(waitForFile(t, pidFile))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			cancel()
			if err := within(t, cmd.Wait); !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want canceled", err)
			}
			if got := staysAlive(pid); got != tt.wantAlive {
				t.Errorf("child alive = %v, want %v", got, tt.wantAlive)
			}
		})
	}
}

// TestEndGroup checks what becomes of a child that a command leaves behind when
// it ends by itself.
func TestEndGroup(t *testing.T) {
	const (
		closed  = " >/dev/null 2>&1"
		ignores = "(trap '' TERM; exec sleep 60)"
	)
	tests := []struct {
		name      string
		child     string
		exit      int
		option    func(*Cmd)
		wantAlive bool
	}{
		{name: "after success", child: "sleep 60" + closed, option: func(c *Cmd) { c.TerminateFirst().EndGroup() }},
		{name: "after a failure", child: "sleep 60" + closed, exit: 3, option: func(c *Cmd) { c.TerminateFirst().EndGroup() }},
		{name: "a child on the output", child: "sleep 60", option: func(c *Cmd) { c.EndGroup() }},
		{name: "a child that ignores the request", child: ignores + closed, option: func(c *Cmd) { c.TerminateFirst().EndGroup() }},
		{name: "kill group alone", child: "sleep 60" + closed, option: func(c *Cmd) { c.KillGroup() }, wantAlive: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pidFile := filepath.Join(t.TempDir(), "pid")
			script := fmt.Sprintf("%s & echo $! > %q; exit %d", tt.child, pidFile, tt.exit)
			cmd := Command(context.Background(), shell, "-c", script)
			cmd.WaitDelay = shortDelay
			// Not a file, so that os/exec needs a pipe, which the child can hold.
			cmd.Stdout = &strings.Builder{}
			tt.option(cmd)

			err := within(t, cmd.Run)

			var exit *exec.ExitError
			if tt.exit == 0 && err != nil || tt.exit != 0 && (!errors.As(err, &exit) || exit.ExitCode() != tt.exit) {
				t.Fatalf("error = %v, want exit status %d", err, tt.exit)
			}
			pid, err := strconv.Atoi(waitForFile(t, pidFile))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			if got := staysAlive(pid); got != tt.wantAlive {
				t.Errorf("child alive = %v, want %v", got, tt.wantAlive)
			}
		})
	}
}

// staysAlive gives a killed process time to go.
func staysAlive(pid int) bool {
	for range 50 {
		if !running(pid) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
	return true
}

// running reports whether pid is alive. A killed process whose new parent has
// not collected it is a zombie, which signal 0 still finds.
func running(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	return err != nil || !strings.Contains(string(stat), ") Z ")
}

func TestSignalProcessThatIsGone(t *testing.T) {
	cmd := Command(context.Background(), shell, "-c", "exit 0").KillGroup()
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	for _, group := range []bool{true, false} {
		if err := signalProcess(cmd.Process, syscall.SIGKILL, group); !errors.Is(err, os.ErrProcessDone) {
			t.Errorf("signalProcess(group=%v) = %v, want ErrProcessDone", group, err)
		}
	}
}

func TestInterrupted(t *testing.T) {
	tests := []struct {
		err  error
		want bool
	}{
		{err: nil},
		{err: errors.New("exit status 1")},
		{err: context.Canceled, want: true},
		{err: fmt.Errorf("git fetch: %w", context.DeadlineExceeded), want: true},
	}
	for _, tt := range tests {
		if got := Interrupted(tt.err); got != tt.want {
			t.Errorf("Interrupted(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

func TestSignaled(t *testing.T) {
	tests := []struct {
		name   string
		script string
		want   bool
	}{
		{name: "succeeded", script: "exit 0"},
		{name: "failed", script: "exit 130"},
		{name: "interrupted", script: "kill -INT $$; sleep 5", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := Command(t.Context(), shell, "-c", tt.script).Run(); Signaled(err) != tt.want {
				t.Errorf("Signaled(%v) = %v, want %v", err, !tt.want, tt.want)
			}
		})
	}
	if Signaled(context.Canceled) {
		t.Error("the end of the context counts as a signal")
	}
}

func TestStoppedAfter(t *testing.T) {
	failure := errors.New("exit status 1")
	cases := []struct {
		name string
		ctx  func(*testing.T) context.Context
		err  error
		want string
	}{
		{"succeeded", (*testing.T).Context, nil, "<nil>"},
		{"failed", (*testing.T).Context, failure, "exit status 1"},
		{"took too long", (*testing.T).Context, context.DeadlineExceeded, "stopped after 5m0s: context deadline exceeded"},
		{"caller gave up", canceled, context.Canceled, "context canceled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := StoppedAfter(tc.ctx(t), 5*time.Minute, tc.err)
			if fmt.Sprint(got) != tc.want {
				t.Errorf("StoppedAfter() = %v, want %s", got, tc.want)
			}
			if !errors.Is(got, tc.err) {
				t.Errorf("StoppedAfter() = %v, which does not wrap %v", got, tc.err)
			}
		})
	}
}

func TestAbandonAfter(t *testing.T) {
	failure := errors.New("exit status 1")
	never := make(chan struct{})
	t.Cleanup(func() { close(never) })
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	cases := []struct {
		name  string
		ctx   context.Context
		grace time.Duration
		run   func() error
		want  error
	}{
		{"ends by itself", t.Context(), 0, func() error { return failure }, failure},
		{"ends when stopped", ended, returnBudget, func() error { return failure }, failure},
		{"does not end", ended, shortDelay, func() error { <-never; return nil }, context.Canceled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := within(t, func() error { return abandonAfter(tc.ctx, tc.grace, tc.run) })
			if !errors.Is(err, tc.want) {
				t.Errorf("abandonAfter() = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRunOrAbandonReturnsWhatRunDoes(t *testing.T) {
	cases := []struct {
		name, script string
		timeout      time.Duration
		want         string
	}{
		{"succeeds", "exit 0", returnBudget, "<nil>"},
		{"fails", "exit 3", returnBudget, "exit status 3"},
		{"is stopped", "exec sleep 60", shortDelay, "context deadline exceeded"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), tc.timeout)
			defer cancel()
			err := within(t, Command(ctx, shell, "-c", tc.script).RunOrAbandon)
			if fmt.Sprint(err) != tc.want {
				t.Errorf("RunOrAbandon() = %v, want %s", err, tc.want)
			}
		})
	}
}

func TestOutputCut(t *testing.T) {
	tests := []struct {
		name, script string
		delay        time.Duration
		want         bool
	}{
		{"all read", "echo done", DefaultWaitDelay, false},
		{"a child holds the output", lingeringChild, shortDelay, true},
		{"a failure", "exit 1", DefaultWaitDelay, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := Command(context.Background(), shell, "-c", tt.script).EndGroup()
			cmd.WaitDelay = tt.delay
			_ = within(t, func() error { _, err := cmd.Output(); return err })
			if got := cmd.OutputCut(); got != tt.want {
				t.Errorf("OutputCut() = %v, want %v", got, tt.want)
			}
		})
	}
}
