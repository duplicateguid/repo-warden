package security

import (
	"bytes"
	"context"
	"errors"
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
	if host := commandHostOf(ctx); host != nil {
		cmd.Env = append(os.Environ(), host.Env...)
		cmd.WaitDelay = host.StopDelay
	}
	return cmd
}

// CommandHost is what the background job of a fix has to do with the programs
// that the fix starts.
type CommandHost struct {
	// Env is added to the environment of each, to tell it from others.
	Env []string
	// Started is told of each that leads a process group and can take long. An
	// error ends the program.
	Started func(pid int) error
	// StopDelay is how long each step of stopping one may take, in place of the
	// delays of a fix that runs in the daemon.
	StopDelay time.Duration
}

// commandHostKey is the key of the CommandHost in a context.
type commandHostKey struct{}

func withCommandHost(ctx context.Context, host CommandHost) context.Context {
	return context.WithValue(ctx, commandHostKey{}, &host)
}

// commandHostOf returns the CommandHost of ctx, nil outside of a background job.
func commandHostOf(ctx context.Context) *CommandHost {
	host, _ := ctx.Value(commandHostKey{}).(*CommandHost)
	return host
}

// waitHosted waits for a command that was started, having told the background job
// of it, if there is one. stop ends the command's context.
func waitHosted(ctx context.Context, cmd *boundedexec.Cmd, stop context.CancelFunc) error {
	host := commandHostOf(ctx)
	if host == nil {
		return cmd.Wait()
	}
	if err := host.Started(cmd.Process.Pid); err != nil {
		// Nobody would find it if this process were killed.
		stop()
		return errors.Join(err, cmd.Wait())
	}
	return cmd.Wait()
}

// combinedOutput is that of a command which, in a background job, the job is told
// of. stop ends the command's context.
func combinedOutput(ctx context.Context, cmd *boundedexec.Cmd, stop context.CancelFunc) ([]byte, error) {
	if commandHostOf(ctx) == nil {
		return cmd.CombinedOutput()
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	err := waitHosted(ctx, cmd, stop)
	return out.Bytes(), err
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
	out, err := combinedOutput(bounded, cmd, cancel)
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
