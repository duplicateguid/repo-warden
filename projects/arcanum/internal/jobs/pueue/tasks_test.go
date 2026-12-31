package pueue

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
)

const (
	runningTask = `{"Running":{"start":"` + startedAt + `"}}`
	queuedTask  = `{"Queued":{}}`
)

// ranOnly checks the one call that is not a question: want is what follows the
// configuration, and nothing for no call.
func ranOnly(t *testing.T, c *Client, f *fake, want ...string) {
	t.Helper()
	var changes [][]string
	for _, call := range f.calls() {
		if call[1] == "--version" {
			continue
		}
		if call[0] != clientName || call[1] != "--config" || call[2] != c.paths().config {
			t.Errorf("%v is not for this instance", call)
		}
		if call[3] != "status" {
			changes = append(changes, call[3:])
		}
	}
	if len(want) == 0 {
		if len(changes) > 0 {
			t.Errorf("ran %q, want nothing", changes)
		}
		return
	}
	if len(changes) != 1 || !slices.Equal(changes[0], want) {
		t.Errorf("ran %q, want %q", changes, want)
	}
}

func TestEnsureGroup(t *testing.T) {
	tests := map[string]struct {
		group    Group
		parallel int
		want     []string
	}{
		"new":       {"other", 3, []string{"group", "add", "--parallel=3", "other"}},
		"changed":   {GroupCommands, 6, []string{"parallel", "--group=arcanum", "6"}},
		"unchanged": {GroupCommands, 4, nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c, f := newRunning(t, statusJSON())
			if err := c.EnsureGroup(t.Context(), tt.group, tt.parallel); err != nil {
				t.Fatal(err)
			}
			ranOnly(t, c, f, tt.want...)
		})
	}
}

func TestEnsureGroupFails(t *testing.T) {
	c, f := newFake(t)
	if err := c.EnsureGroup(t.Context(), GroupAgents, 0); err == nil {
		t.Error("a limit of 0, which is none to pueue, was accepted")
	}
	if len(f.calls()) > 0 {
		t.Errorf("ran %v", f.calls())
	}
	if err := c.EnsureGroup(t.Context(), GroupAgents, 1); err == nil {
		t.Error("EnsureGroup() succeeded without an instance")
	}
}

func TestStartGroupAndClearFinished(t *testing.T) {
	c, f := newRunning(t, statusJSON())
	if err := c.StartGroup(t.Context(), GroupAgents); err != nil {
		t.Fatal(err)
	}
	ranOnly(t, c, f, "start", "--group=arcanum-agents")

	c, f = newRunning(t, statusJSON())
	if err := c.ClearFinished(t.Context(), GroupCommands); err != nil {
		t.Fatal(err)
	}
	ranOnly(t, c, f, "clean", "--group=arcanum")
}

func TestAdd(t *testing.T) {
	c, f := newRunning(t, statusJSON())
	id, err := c.Add(t.Context(), GroupAgents, "abc123")
	if err != nil || id != 7 {
		t.Errorf("Add() = %d, %v", id, err)
	}
	ranOnly(t, c, f, "add", "--print-task-id", "--escape", "--group=arcanum-agents", "--label=abc123",
		"--", testArc, "job", "run", "abc123")
}

func TestAddRefuses(t *testing.T) {
	ids := []string{"", "-x", "--help", "a b", "a;b", "$(x)", "../a", "a\nb", "a\n", strings.Repeat("a", 65)}
	c, f := newRunning(t, statusJSON())
	for _, id := range ids {
		if _, err := c.Add(t.Context(), GroupCommands, id); err == nil {
			t.Errorf("Add(%q) succeeded", id)
		}
		if err := c.Kill(t.Context(), id); err == nil {
			t.Errorf("Kill(%q) succeeded", id)
		}
	}
	c.arcPath = "arc"
	if _, err := c.Add(t.Context(), GroupCommands, "abc"); err == nil {
		t.Error("Add() accepted a relative path of arc")
	}
	if len(f.calls()) > 0 {
		t.Errorf("ran %v", f.calls())
	}
}

func TestAddFails(t *testing.T) {
	c, f := newRunning(t, statusJSON())
	f.write("added", secretValue)
	if _, err := c.Add(t.Context(), GroupCommands, "abc"); err == nil || strings.Contains(err.Error(), secretValue) {
		t.Errorf("Add() = %v, want an error without the output", err)
	}
	f.write(brokenFile, strings.Repeat("x", 2*maxErrorText))
	_, err := c.Add(t.Context(), GroupCommands, "abc")
	if err == nil || strings.Contains(err.Error(), secretValue) {
		t.Fatalf("Add() = %v, want an error without the output", err)
	}
	if n := strings.Count(err.Error(), "x"); n < maxErrorText || n > maxErrorText+5 {
		t.Errorf("the error has %d characters of what pueue said, want %d", n, maxErrorText)
	}
}

func TestKill(t *testing.T) {
	tests := map[string]struct {
		task string
		want error
	}{
		"running": {taskJSON(3, `"abc"`, runningTask), nil},
		"paused":  {taskJSON(3, `"abc"`, `{"Paused":{}}`), nil},
		"queued":  {taskJSON(3, `"abc"`, queuedTask), ErrNotRunning},
		"ended":   {taskJSON(3, `"abc"`, done(`"Success"`)), ErrNotRunning},
		// The number was given out again after a clear.
		"another job's": {taskJSON(3, `"other"`, runningTask), ErrNoTask},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c, f := newRunning(t, statusJSON(tt.task))
			if err := c.Kill(t.Context(), "abc"); !errors.Is(err, tt.want) {
				t.Errorf("Kill() = %v, want %v", err, tt.want)
			}
			if tt.want == nil {
				ranOnly(t, c, f, "kill", "3")
				return
			}
			ranOnly(t, c, f)
		})
	}
}

func appendLog(t *testing.T, path, text string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err := file.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func readLog(t *testing.T, log io.Reader, want string) {
	t.Helper()
	got, err := io.ReadAll(log)
	if err != nil || string(got) != want {
		t.Errorf("read %q, %v; want %q", got, err, want)
	}
}

func TestOpenLog(t *testing.T) {
	c, _ := newRunning(t, statusJSON(taskJSON(3, `"abc"`, runningTask)))
	if _, err := c.OpenLog(t.Context(), "abc", 0); !errors.Is(err, ErrNoLog) {
		t.Errorf("OpenLog() = %v, want ErrNoLog", err)
	}
	if err := os.Mkdir(c.paths().taskLogs, 0o700); err != nil {
		t.Fatal(err)
	}
	// Not UTF-8, which pueue itself would refuse to print.
	appendLog(t, c.logPath(3), "one\xfftwo")

	log, err := c.OpenLog(t.Context(), "abc", 4)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = log.Close() }()
	readLog(t, log, "two")
	appendLog(t, c.logPath(3), "three")
	readLog(t, log, "three")

	// A clear, and another job's task under the same number.
	if err := os.Remove(c.logPath(3)); err != nil {
		t.Fatal(err)
	}
	appendLog(t, c.logPath(3), "one\xfftwothreeANOTHER JOB")
	readLog(t, log, "")
}

func TestOpenLogRefuses(t *testing.T) {
	c, _ := newRunning(t, statusJSON(taskJSON(3, `"abc"`, runningTask)))
	if err := os.Mkdir(c.paths().taskLogs, 0o700); err != nil {
		t.Fatal(err)
	}
	appendLog(t, c.logPath(3), "12345")
	for _, offset := range []int64{-1, 6} {
		if _, err := c.OpenLog(t.Context(), "abc", offset); !errors.Is(err, ErrBadOffset) {
			t.Errorf("OpenLog() at %d = %v, want ErrBadOffset", offset, err)
		}
	}
	end, err := c.OpenLog(t.Context(), "abc", 5)
	if err != nil {
		t.Fatalf("OpenLog() at the end = %v", err)
	}
	_ = end.Close()
	if _, err := c.OpenLog(t.Context(), "other", 0); !errors.Is(err, ErrNoTask) {
		t.Errorf("OpenLog() = %v, want ErrNoTask", err)
	}
}
