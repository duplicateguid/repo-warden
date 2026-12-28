package security

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/testenv"
)

const (
	// envAgentLaunches names the file the guard appends to for each agent
	// command it refuses: the directory the agent would have run in.
	envAgentLaunches = "ARCANUM_TEST_AGENT_LAUNCHES"
	// envAgentSeen names a file a test may set, to which the guard writes the
	// worktree list of that directory at the moment the agent would start.
	envAgentSeen = "ARCANUM_TEST_AGENT_SEEN"
	// envRealAgent names the file the stand-in agent binaries write to. It
	// must stay empty: a line in it means an agent command got past the guard.
	envRealAgent = "ARCANUM_TEST_REAL_AGENT"

	// guardAgentExit is the exit status of a refused agent command.
	guardAgentExit = 97
)

// guardBashScript stands in for bash. The fix workflow runs its agent as
// `bash -l -c 'claude -p "$1" --dangerously-skip-permissions' …`, with every
// tool approved, so a test that reaches that step would let a real agent loose
// on the machine. Every other command goes to the real bash unchanged.
const guardBashScript = `#!/bin/sh
for arg in "$@"; do
  case "$arg" in
    "claude -p"*|"copilot -p"*)
      printf '%%s\n' "$PWD" >> "$` + envAgentLaunches + `"
      if [ -n "$` + envAgentSeen + `" ]; then
        git -C "$PWD" worktree list --porcelain > "$` + envAgentSeen + `" 2>&1
      fi
      printf 'agent refused under test\n'
      exit %d
      ;;
  esac
done
exec %s "$@"
`

// guardAgentScript stands in for the agent CLIs themselves, in case a command
// reaches a shell some other way.
const guardAgentScript = `#!/bin/sh
printf '%s %s\n' "$0" "$PWD" >> "$` + envRealAgent + `"
exit 98
`

// realBashPath is the bash the guard hands ordinary commands to. A test that
// must run its own stand-in agent through the real shell uses it; it is ""
// where no guard is installed.
var realBashPath string

// TestMain makes it impossible for any test of this package to start a real
// agent, and fails the run if one was started all the same.
func TestMain(m *testing.M) {
	cleanup, err := testenv.Isolate()
	if err != nil {
		fatalf("test isolation: %v", err)
	}
	if runtime.GOOS == "windows" {
		code := m.Run()
		cleanup()
		os.Exit(code)
	}
	dir, err := os.MkdirTemp("", "arcanum-agent-guard-")
	if err != nil {
		fatalf("agent guard: %v", err)
	}
	realAgent := filepath.Join(dir, "real-agent.log")
	if err := installAgentGuard(dir, realAgent); err != nil {
		fatalf("agent guard: %v", err)
	}

	code := m.Run()

	if out, err := os.ReadFile(realAgent); err == nil && len(out) > 0 {
		_, _ = fmt.Fprintf(os.Stderr, "an agent CLI was started by a test:\n%s", out)
		code = 1
	}
	_ = os.RemoveAll(dir)
	cleanup()
	os.Exit(code)
}

func fatalf(format string, args ...any) {
	_, _ = fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

// installAgentGuard puts the stand-ins first on PATH and points HOME at an
// empty directory, so that a login shell's profile cannot put the user's own
// tools back in front of them.
func installAgentGuard(dir, realAgent string) error {
	realBash, err := exec.LookPath("bash")
	if err != nil {
		return err
	}
	realBashPath = realBash
	bin := filepath.Join(dir, "bin")
	home := filepath.Join(dir, "home")
	for _, d := range []string{bin, home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	scripts := map[string]string{
		"bash":    fmt.Sprintf(guardBashScript, guardAgentExit, realBash),
		"claude":  guardAgentScript,
		"copilot": guardAgentScript,
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			return err
		}
	}
	env := map[string]string{
		"PATH":           bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME":           home,
		envAgentLaunches: filepath.Join(dir, "launches.log"),
		envRealAgent:     realAgent,
	}
	for key, value := range env {
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return nil
}

// The guard itself: an agent command is refused and recorded, and anything
// else still runs in the real shell.
func TestAgentGuardRefusesAgentCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the guard is a POSIX sh script")
	}
	launches := filepath.Join(t.TempDir(), "launches.log")
	t.Setenv(envAgentLaunches, launches)
	dir := t.TempDir()

	for _, command := range []string{
		`claude -p "$1" --dangerously-skip-permissions`,
		`claude -p "$1" --model opus --dangerously-skip-permissions`,
		`copilot -p "$1" --model gpt --allow-all`,
	} {
		out, err := runCommand(t.Context(), dir, command, worktreeCommandTimeout)
		if err == nil || !strings.Contains(out, "agent refused under test") {
			t.Errorf("%q ran: %q, %v", command, out, err)
		}
	}
	recorded, err := os.ReadFile(launches)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(recorded), "\n"); got != 3 {
		t.Errorf("%d launches recorded, want 3:\n%s", got, recorded)
	}

	out, err := runCommand(t.Context(), dir, "printf through", worktreeCommandTimeout)
	if err != nil || !strings.Contains(out, "through") {
		t.Errorf("an ordinary command did not run: %q, %v", out, err)
	}
}
