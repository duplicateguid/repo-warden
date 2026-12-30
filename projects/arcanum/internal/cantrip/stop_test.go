//go:build unix

package cantrip

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
)

// returnBudget is far above what stopping a cantrip takes and far below the time
// that the commands sleep.
const returnBudget = 20 * time.Second

var errStop = errors.New("the service stops")

// childOf returns the ID that a command wrote to path, once it has.
func childOf(t *testing.T, path string) int {
	t.Helper()
	for deadline := time.Now().Add(returnBudget); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		data, _ := os.ReadFile(path)
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			return pid
		}
	}
	t.Fatal("the command did not start")
	return 0
}

func assertEnded(t *testing.T, pid int) {
	t.Helper()
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Errorf("child %d was left running", pid)
	}
}

// hanging starts a child, records its ID in the file, and waits for it.
func hanging(child string) string {
	return "sleep 60 & echo $! > '" + child + "'; wait"
}

// TestStopEndsTheCantripAndStartsNoOther covers a service that stops during a
// cantrip of every repository.
func TestStopEndsTheCantripAndStartsNoOther(t *testing.T) {
	child := filepath.Join(t.TempDir(), "child")
	first, second := t.TempDir(), t.TempDir()
	ctx, stop := context.WithCancelCause(ForService(t.Context()))
	defer stop(nil)
	c := config.Cantrip{Run: hanging(child), Scope: "all"}
	results := make(chan []Result, 1)
	go func() { results <- Execute(ctx, "hang", c, []string{first, second}, nil) }()
	pid := childOf(t, child)
	if err := os.Remove(child); err != nil {
		t.Fatal(err)
	}
	stop(errStop)

	select {
	case got := <-results:
		assertEnded(t, pid)
		if len(got) != 2 {
			t.Fatalf("results = %+v, want one per repository", got)
		}
		for _, result := range got {
			if result.ExitCode != -1 || result.Error != "stopped: "+errStop.Error() {
				t.Errorf("result = %+v, want why it was stopped", result)
			}
		}
	case <-time.After(returnBudget):
		t.Fatal("the cantrip goes on")
	}
	if _, err := os.Stat(child); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat() = %v, want the second repository left alone", err)
	}
}

func TestStoppedContextRunsNothing(t *testing.T) {
	ctx, stop := context.WithCancelCause(ForService(t.Context()))
	stop(errStop)
	dir := t.TempDir()
	ran := filepath.Join(t.TempDir(), "ran")
	mark := ": > '" + ran + "'"
	tests := []struct {
		name    string
		cantrip config.Cantrip
	}{
		{name: "command", cantrip: config.Cantrip{Run: mark}},
		{name: "detached", cantrip: config.Cantrip{Run: mark, Detach: true}},
		{name: "condition", cantrip: config.Cantrip{Run: mark, Condition: "true"}},
		{name: "branch", cantrip: config.Cantrip{Run: mark + " {repo.branch}"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := Execute(ctx, tt.name, tt.cantrip, []string{dir}, nil)
			if len(results) != 1 || results[0].Error != "stopped: "+errStop.Error() {
				t.Errorf("results = %+v, want a refusal", results)
			}
			result := executeInDir(ctx, tt.name, tt.cantrip, dir, nil)
			if result.Error != "stopped: "+errStop.Error() {
				t.Errorf("executeInDir() = %+v, want a refusal", result)
			}
			if _, err := os.Stat(ran); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("Stat() = %v, want nothing run", err)
			}
		})
	}
	if CheckCondition(ctx, "", dir, nil) {
		t.Error("CheckCondition() = true under an ended context")
	}
}

func TestCantripOverItsTimeSaysSo(t *testing.T) {
	old := runTimeout
	runTimeout = 300 * time.Millisecond
	t.Cleanup(func() { runTimeout = old })
	for name, ctx := range map[string]context.Context{"service": ForService(t.Context()), "terminal": t.Context()} {
		t.Run(name, func(t *testing.T) {
			got := Execute(ctx, "slow", config.Cantrip{Run: "sleep 60"}, []string{t.TempDir()}, nil)
			if len(got) != 1 || got[0].ExitCode != -1 || !strings.HasPrefix(got[0].Error, "stopped after 300ms") {
				t.Errorf("results = %+v, want why it was stopped", got)
			}
		})
	}
}

// A process that a cantrip leaves behind holds the output open. The cantrip has
// succeeded and does not wait for it.
func TestCantripLeavingAProcessBehindEnds(t *testing.T) {
	child := filepath.Join(t.TempDir(), "child")
	c := config.Cantrip{Run: "echo started; sleep 60 & echo $! > '" + child + "'"}
	started := time.Now()
	got := Execute(ForService(t.Context()), "leave", c, []string{t.TempDir()}, nil)
	defer func() { _ = syscall.Kill(childOf(t, child), syscall.SIGKILL) }()
	if took := time.Since(started); took > returnBudget {
		t.Errorf("took %s", took)
	}
	if len(got) != 1 || got[0].ExitCode != 0 || got[0].Error != "" || !strings.Contains(got[0].Output, "started") {
		t.Errorf("results = %+v, want its success and output", got)
	}
}

// Only the cantrip of a service has a session of its own: at a terminal, Ctrl-C
// has to reach it.
func TestOnlyAServiceCantripHasItsOwnSession(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
		want bool
	}{
		{name: "terminal", ctx: t.Context()},
		{name: "service", ctx: ForService(t.Context()), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attr := buildCantripCmd(tt.ctx, t.TempDir(), "true", nil).SysProcAttr
			if got := attr != nil && attr.Setsid; got != tt.want {
				t.Errorf("own session = %v, want %v", got, tt.want)
			}
		})
	}
}

// At a terminal the signal that ends arc's context reaches the cantrip too. Its
// shell must be left to run a trap, and not be killed. SIGTERM stands in for
// Ctrl-C, which a test run in the background may ignore.
func TestEndedContextLeavesATerminalCantripToCleanUp(t *testing.T) {
	tests := []struct {
		name string
		make func(hangs string) config.Cantrip
	}{
		{name: "command", make: func(hangs string) config.Cantrip { return config.Cantrip{Run: hangs} }},
		{name: "condition", make: func(hangs string) config.Cantrip { return config.Cantrip{Run: "true", Condition: hangs} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			shell, cleaned := filepath.Join(dir, "shell"), filepath.Join(dir, "cleaned")
			c := tt.make("trap 'kill $!; : > \"" + cleaned + "\"; exit 3' TERM; sleep 60 & echo $$ > '" + shell + "'; wait")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			results := make(chan []Result, 1)
			go func() { results <- Execute(ctx, "trap", c, []string{t.TempDir(), t.TempDir()}, nil) }()
			pid := childOf(t, shell)
			if err := os.Remove(shell); err != nil {
				t.Fatal(err)
			}
			cancel()
			select {
			case got := <-results:
				t.Fatalf("results = %+v, want the cantrip left running", got)
			case <-time.After(200 * time.Millisecond):
			}
			if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-results:
				if len(got) != 2 || got[1].Error != "stopped: "+context.Canceled.Error() {
					t.Errorf("results = %+v, want the second repository left out", got)
				}
			case <-time.After(returnBudget):
				t.Fatal("the cantrip goes on")
			}
			if _, err := os.Stat(cleaned); err != nil {
				t.Errorf("Stat() = %v, want the trap to have run", err)
			}
			if _, err := os.Stat(shell); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("Stat() = %v, want nothing run in the second repository", err)
			}
		})
	}
}

// A detached cantrip is not waited for by its caller, but must not stay behind as
// a zombie once it has ended.
func TestDetachedCantripIsReaped(t *testing.T) {
	shell := filepath.Join(t.TempDir(), "shell")
	c := config.Cantrip{Run: "echo $$ > '" + shell + "'", Detach: true}
	got := Execute(t.Context(), "detached", c, []string{t.TempDir()}, nil)
	if len(got) != 1 || got[0].ExitCode != 0 {
		t.Fatalf("results = %+v, want it launched", got)
	}
	pid := childOf(t, shell)
	// A zombie still takes a signal.
	for deadline := time.Now().Add(returnBudget); !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("process %d was not reaped", pid)
		}
	}
}
