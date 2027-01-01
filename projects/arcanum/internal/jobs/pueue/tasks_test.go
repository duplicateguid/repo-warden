package pueue

import (
	"context"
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

func TestStartGroup(t *testing.T) {
	c, f := newRunning(t, statusJSON())
	if err := c.StartGroup(t.Context(), GroupAgents); err != nil {
		t.Fatal(err)
	}
	ranOnly(t, c, f, "start", "--group=arcanum-agents")
}

func TestJ2_TheCommandIsArcJobRun(t *testing.T) {
	c, f := newRunning(t, statusJSON())
	id, err := c.Add(t.Context(), GroupAgents, "abc123")
	if err != nil || id != 7 {
		t.Errorf("Add() = %d, %v", id, err)
	}
	ranOnly(t, c, f, "add", "--print-task-id", "--escape", "--group=arcanum-agents", "--label=abc123",
		"--", testArc, "job", "run", "abc123")
}

func TestJ2_OnlyAnIDGetsIntoACommandLine(t *testing.T) {
	ids := []string{"", "-x", "--help", "a b", "a;b", "$(x)", "../a", "a\nb", "a\n", strings.Repeat("a", 65)}
	c, f := newRunning(t, statusJSON())
	for _, id := range ids {
		if _, err := c.Add(t.Context(), GroupCommands, id); err == nil {
			t.Errorf("Add(%q) succeeded", id)
		}
		for name, act := range actions(c) {
			if err := act(t.Context(), id); err == nil {
				t.Errorf("%s(%q) succeeded", name, id)
			}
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

// actions are what is done to the task of a job.
func actions(c *Client) map[string]func(ctx context.Context, id string) error {
	return map[string]func(ctx context.Context, id string) error{
		"Terminate": c.Terminate, "Kill": c.Kill, "Remove": c.Remove,
	}
}

func TestKillAndTerminate(t *testing.T) {
	tests := map[string]struct {
		task string
		want error
	}{
		"running": {taskJSON(3, `"abc"`, runningTask), nil},
		"paused":  {taskJSON(3, `"abc"`, `{"Paused":{}}`), nil},
		"queued":  {taskJSON(3, `"abc"`, queuedTask), ErrNotRunning},
		"ended":   {taskJSON(3, `"abc"`, done(`"Success"`)), ErrNotRunning},
		// The number was given out again after a removal.
		"another job's": {taskJSON(3, `"other"`, runningTask), ErrNoTask},
	}
	commands := map[string][]string{"Kill": {"kill", "3"}, "Terminate": {"kill", "--signal=sigterm", "3"}}
	for name, tt := range tests {
		for action, command := range commands {
			t.Run(name+"/"+action, func(t *testing.T) {
				c, f := newRunning(t, statusJSON(tt.task))
				if err := actions(c)[action](t.Context(), "abc"); !errors.Is(err, tt.want) {
					t.Errorf("%s() = %v, want %v", action, err, tt.want)
				}
				if tt.want == nil {
					ranOnly(t, c, f, command...)
					return
				}
				ranOnly(t, c, f)
			})
		}
	}
}

// onRemove is a pueue whose remove first runs the given line of shell.
func onRemove(line string) string {
	return strings.Replace(fakeClient, "add)", "remove) "+line+" ;;\nadd)", 1)
}

func TestRemove(t *testing.T) {
	const (
		gone  = `cp "$HOME/after" "$HOME/status.json"`
		fails = `; echo "cannot" >&2; exit 1`
	)
	queued := statusJSON(taskJSON(3, `"abc"`, queuedTask))
	started := statusJSON(taskJSON(3, `"abc"`, runningTask))
	tests := map[string]struct {
		before, after string
		onRemove      string
		want          error
		runs          bool
	}{
		"queued":        {before: queued, after: statusJSON(), onRemove: gone, runs: true},
		"ended":         {before: statusJSON(taskJSON(3, `"abc"`, done(`"Killed"`))), after: statusJSON(), onRemove: gone, runs: true},
		"running":       {before: started, want: ErrRunning},
		"paused":        {before: statusJSON(taskJSON(3, `"abc"`, `{"Paused":{}}`)), want: ErrRunning},
		"another job's": {before: statusJSON(taskJSON(3, `"other"`, queuedTask)), want: ErrNoTask},
		// It started between the question and the removal.
		"started, and pueue fails":           {before: queued, after: started, onRemove: gone + fails, want: ErrRunning, runs: true},
		"started, and pueue does not say so": {before: queued, after: started, onRemove: gone, want: ErrRunning, runs: true},
		"gone although pueue fails":          {before: queued, after: statusJSON(), onRemove: gone + fails, runs: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c, f := newRunning(t, tt.before)
			f.write("after", tt.after)
			f.program(clientName, onRemove(tt.onRemove))
			if err := c.Remove(t.Context(), "abc"); !errors.Is(err, tt.want) {
				t.Errorf("Remove() = %v, want %v", err, tt.want)
			}
			if tt.runs {
				ranOnly(t, c, f, "remove", "3")
				return
			}
			ranOnly(t, c, f)
		})
	}
}

func TestRemoveThatDoesNothingFails(t *testing.T) {
	for name, line := range map[string]string{
		"quietly":                   ":",
		"with an error":             `echo "cannot" >&2; exit 1`,
		"without pueued afterwards": `rm "$HOME/running"`,
	} {
		t.Run(name, func(t *testing.T) {
			c, f := newRunning(t, statusJSON(taskJSON(3, `"abc"`, queuedTask)))
			f.program(clientName, onRemove(line))
			if err := c.Remove(t.Context(), "abc"); err == nil || errors.Is(err, ErrRunning) {
				t.Errorf("Remove() = %v, want a failure", err)
			}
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

	// A removal, and another job's task under the same number.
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
