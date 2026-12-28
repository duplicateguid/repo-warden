//go:build unix

package boundedexec

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/creack/pty"
)

// reportTerminalEnv makes TestReportTerminal exit with the answer. A process
// cannot change its own terminal, so TestHasTerminal asks one that it starts.
const (
	reportTerminalEnv = "BOUNDEDEXEC_REPORT_TERMINAL"
	hasTerminalOutput = "has a terminal"
	noTerminalOutput  = "has no terminal"
)

func TestReportTerminal(t *testing.T) {
	if os.Getenv(reportTerminalEnv) == "" {
		t.Skip("only runs for TestHasTerminal")
	}
	if HasTerminal() {
		_, _ = os.Stdout.WriteString(hasTerminalOutput + "\n")
		return
	}
	_, _ = os.Stdout.WriteString(noTerminalOutput + "\n")
}

func TestHasTerminal(t *testing.T) {
	args := []string{"-test.run=^TestReportTerminal$"}
	env := append(os.Environ(), reportTerminalEnv+"=1")

	t.Run("in a session of its own", func(t *testing.T) {
		cmd := Command(t.Context(), os.Args[0], args...).KillGroup()
		cmd.Env = env
		out, err := cmd.Output()
		if err != nil || !strings.Contains(string(out), noTerminalOutput) {
			t.Errorf("output = %q, %v, want %q", out, err, noTerminalOutput)
		}
	})
	t.Run("at a terminal", func(t *testing.T) {
		cmd := exec.CommandContext(t.Context(), os.Args[0], args...)
		cmd.Env = env
		tty, err := pty.Start(cmd)
		if err != nil {
			t.Skipf("no terminal can be made here: %v", err)
		}
		defer func() { _ = tty.Close() }()
		// Reading fails once the process has closed its end.
		out, _ := io.ReadAll(tty)
		if err := cmd.Wait(); err != nil || !strings.Contains(string(out), hasTerminalOutput) {
			t.Errorf("output = %q, %v, want %q", out, err, hasTerminalOutput)
		}
	})
}
