package security

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/shellenv"
)

// shellPath returns the shell used to run build/scan commands. On Windows a
// bare "bash" resolves to WSL's bash (System32 precedes Git on PATH), which
// cannot see the Windows filesystem layout and fails with execvpe(/bin/bash).
// Git Bash is located explicitly instead.
func shellPath() string { return shellenv.Path() }

// shellArgs builds the shell arguments. A login shell is skipped on Windows so
// the inherited PATH (which carries gol, grype and docker) survives instead
// of being rebuilt by a POSIX-oriented .bash_profile.
func shellArgs(command string, extra ...string) []string { return shellenv.Args(command, extra...) }

// shellQuote renders s as a single shell word.
func shellQuote(s string) string { return shellenv.Quote(s) }

// lowPriorityPrefix puts the shell that runs a command, and so everything the
// command starts, at nice 19 and in the idle I/O class. A host that lacks one of
// the two tools runs the command at the usual priority in that respect.
//
// It does not reach what a command asks another process to do, such as an image
// build that the Docker daemon runs.
const lowPriorityPrefix = "renice -n 19 -p $$ >/dev/null 2>&1; ionice -c 3 -p $$ >/dev/null 2>&1; "

// boundedCommand returns a command that runs in dir until it ends or ctx does.
// It is the one place this package starts a process, which execguard checks.
//
// The work is done by what the command starts (a build, grype, an agent's
// tools), so its whole process group is stopped, and has ended before the
// caller goes on. It is asked to stop first, so that git removes its lock files.
//
// That reaches what stays in the group and no more. Claude Code starts the
// shell of each tool in a session of its own, which is outside it: such a tool
// is stopped only by the agent, when the agent is asked to stop, and one the
// agent leaves behind runs on. agentCommand gives the agent longer for that.
func boundedCommand(ctx context.Context, dir, name string, args ...string) *boundedexec.Cmd {
	cmd := boundedexec.Command(ctx, name, args...).TerminateFirst().KillGroup()
	cmd.Dir = dir
	cmd.WaitDelay = commandWaitDelay
	return cmd
}

// commandWaitDelay is how long a command that was asked to stop, or that left
// something on its output, is waited for. Tests shorten it.
var commandWaitDelay = boundedexec.DefaultWaitDelay

// runCommand executes a shell command with a timeout. POSIX hosts use a login
// shell so the user's profile is sourced; Windows deliberately does not, so the
// inherited PATH carrying gol, grype and docker survives.
func runCommand(ctx context.Context, dir, command string, timeout time.Duration) (string, error) {
	bounded, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := boundedCommand(bounded, dir, shellPath(), shellArgs(command)...)
	cmd.Env = os.Environ()

	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), explainStop(ctx, timeout, err)
}

// explainStop says how long a command had when it was stopped for taking longer
// than timeout. ctx is the caller's context: when that is what ended the
// command, or nothing did, err is returned as it is.
func explainStop(ctx context.Context, timeout time.Duration, err error) error {
	if ctx.Err() != nil || !boundedexec.Interrupted(err) {
		return err
	}
	return fmt.Errorf("stopped after %s: %w", timeout, err)
}
