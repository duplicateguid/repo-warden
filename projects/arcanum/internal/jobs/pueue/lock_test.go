package pueue

import (
	"os"
	"slices"
	"testing"
	"time"
)

// slowStatus answers status late, and says when it was asked. Task 3 ends
// with its log when it is removed, as in pueue.
const slowStatus = fakeHeader + `case "$3" in
status) touch "$HOME/asked"; sleep 0.5; cat "$HOME/status.json" ;;
remove) rm -f state/task_logs/3.log; echo '{"tasks":{},"groups":{}}' >"$HOME/status.json" ;;
add) cat "$HOME/added" ;;
esac
if [ "$1" = --version ]; then cat "$HOME/pueue.version"; fi
`

// during runs other while first is between looking its task up and acting on
// it, and returns once both are done.
func during(t *testing.T, f *fake, first, other func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- first() }()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(f.home + "/asked"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("status was not asked for")
		}
	}
	if err := other(); err != nil {
		t.Error(err)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// changes are the commands that ran, less questions.
func changes(f *fake) []string {
	var names []string
	for _, call := range f.calls() {
		if call[1] != "--version" && call[3] != "status" {
			names = append(names, call[3])
		}
	}
	return names
}

// A removal and an add between the two would give the number to another task.
func TestKillKeepsItsTaskNumber(t *testing.T) {
	tests := map[string]func(t *testing.T, c *Client) error{
		"remove": func(t *testing.T, c *Client) error { return c.Remove(t.Context(), "ended") },
		"add": func(t *testing.T, c *Client) error {
			_, err := c.Add(t.Context(), GroupCommands, "other")
			return err
		},
	}
	for name, other := range tests {
		t.Run(name, func(t *testing.T) {
			c, f := newRunning(t, statusJSON(taskJSON(3, `"abc"`, runningTask), taskJSON(4, `"ended"`, done(`"Success"`))))
			f.program(clientName, slowStatus)
			during(t, f,
				func() error { return c.Kill(t.Context(), "abc") },
				func() error { return other(t, c) })
			if got, want := changes(f), []string{"kill", name}; !slices.Equal(got, want) {
				t.Errorf("ran %q, want %q", got, want)
			}
		})
	}
}

func TestOpenLogKeepsItsTaskNumber(t *testing.T) {
	c, f := newRunning(t, statusJSON(taskJSON(3, `"abc"`, done(`"Success"`))))
	f.program(clientName, slowStatus)
	if err := os.Mkdir(c.paths().taskLogs, 0o700); err != nil {
		t.Fatal(err)
	}
	appendLog(t, c.logPath(3), "output")
	during(t, f,
		func() error {
			log, err := c.OpenLog(t.Context(), "abc", 0)
			if err != nil {
				return err
			}
			return log.Close()
		},
		func() error { return c.Remove(t.Context(), "abc") })
}
