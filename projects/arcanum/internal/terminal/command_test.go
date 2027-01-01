//go:build !windows

package terminal

import (
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCreateCommandRunsTheProgramAsItIs(t *testing.T) {
	m := NewManager(time.Hour)
	defer m.CloseAll()
	const arg = `$HOME "; exit 3 #`
	dir := t.TempDir()
	sess, err := m.CreateCommand(Command{
		Path: testShellPath,
		Args: []string{"-c", `printf '%s|%s|%s|' "$1" "$TERM" "$GIVEN"; pwd -P`, "sh", arg},
		Env:  []string{"TERM=dumb", "GIVEN=yes", "PATH=/usr/bin:/bin"},
	}, dir, 200, 24)
	if err != nil {
		t.Fatal(err)
	}
	if m.Get(sess.ID) != sess {
		t.Error("the session is not registered")
	}
	// The read fails once the program has ended.
	out, _ := io.ReadAll(sess)
	if want := arg + "|xterm-256color|yes|"; !strings.HasPrefix(string(out), want) {
		t.Errorf("output = %q, want it to start with %q", out, want)
	}
	select {
	case <-sess.Ended():
	case <-time.After(5 * time.Second):
		t.Error("Ended is still open after the program ended")
	}
}

func TestCreateCommandFails(t *testing.T) {
	m := NewManager(time.Hour)
	defer m.CloseAll()
	if sess, err := m.CreateCommand(Command{Path: "/nowhere/agent"}, t.TempDir(), 80, 24); err == nil || sess != nil {
		t.Errorf("CreateCommand() = %v, %v, want an error", sess, err)
	}
	if m.Count() != 0 {
		t.Error("a session that did not start is registered")
	}
}

func TestCreateCommandChangesOnlyTERMAndPWD(t *testing.T) {
	m := NewManager(time.Hour)
	defer m.CloseAll()
	dir := t.TempDir()
	given := []string{"GIVEN=yes", "OTHER=b"}
	sess, err := m.CreateCommand(Command{Path: "/usr/bin/env", Env: append([]string{"PWD=/elsewhere"}, given...)}, dir, 200, 24)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(sess)
	got := strings.Fields(string(out))
	want := []string{"GIVEN=yes", "OTHER=b", "PWD=" + dir, "TERM=xterm-256color"}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("environment = %q, want %q", got, want)
	}
}

const testShellPath = "/bin/sh"

func TestExitAndSizeOfACommand(t *testing.T) {
	sess, err := NewCommandSession(Command{Path: testShellPath, Args: []string{"-c", "exit 3"}}, t.TempDir(), 90, 20)
	if err != nil {
		t.Fatal(err)
	}
	if cols, rows := sess.Size(); cols != 90 || rows != 20 {
		t.Errorf("size = %d x %d, want 90 x 20", cols, rows)
	}
	select {
	case <-sess.Ended():
	case <-time.After(5 * time.Second):
		t.Fatal("the program did not end")
	}
	state, err := sess.Exit()
	if err == nil || state.ExitCode() != 3 || state.Pid() != sess.PID() {
		t.Errorf("Exit() = %v, %v of process %d", state, err, sess.PID())
	}
	if err := sess.Close(); err != nil {
		t.Error(err)
	}
}
