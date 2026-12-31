// Package boundedexec starts subprocesses that cannot hang their caller. Use it
// instead of os/exec for a program that is waited for; execguard fails a file
// that does not. ADR 019 has the reasons.
//
//	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
//	defer cancel()
//	out, err := boundedexec.Command(ctx, "helm", "list").Output()
//
// Give the context a deadline: Command sets none, only a WaitDelay, which closes
// the output that a grandchild still holds open.
//
// By default the process is killed when its context ends. TerminateFirst asks it
// to stop first. KillGroup stops all that it started as well, and returns only
// once that has ended or been killed. EndGroup does so also when the command
// ended by itself.
//
// Run, Output, CombinedOutput and Wait return the context's error when it ended
// the command, nil when only a grandchild held the output (exec.ErrWaitDelay),
// and otherwise what os/exec returned. Output that was read is returned with an
// error too. OutputCut reports the nil that stands for a held output, for a
// caller that needs all of it.
package boundedexec

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"
)

// DefaultWaitDelay is how long a command whose context ended, or that exited
// leaving a child on its output, has before it is killed and its pipes closed.
const DefaultWaitDelay = 2 * time.Second

// pollInterval is how often a group that was told to end is looked at.
const pollInterval = 5 * time.Millisecond

// Cmd is an exec.Cmd bounded by a context. Set its fields (Dir, Env, Stdin,
// WaitDelay) as usual, but leave Cancel to the options.
type Cmd struct {
	*exec.Cmd
	ctx       context.Context
	terminate bool
	group     bool
	endGroup  bool
	outputCut bool
}

// Command returns the command name with args, bounded by ctx.
func Command(ctx context.Context, name string, args ...string) *Cmd {
	c := &Cmd{Cmd: exec.CommandContext(ctx, name, args...), ctx: ctx}
	c.WaitDelay = DefaultWaitDelay
	c.Cancel = c.interrupt
	return c
}

// TerminateFirst has the command asked to stop before it is killed. It returns
// c.
func (c *Cmd) TerminateFirst() *Cmd {
	c.terminate = true
	return c
}

// KillGroup runs the command in a session of its own, and has everything in it
// stopped when the context ends. It returns c.
//
// The command then has no terminal. Ctrl-C does not reach it, so it goes on
// until the context ends, and a program that would ask the user something there,
// such as ssh for a passphrase, fails at once. Do not use it for a command that
// has to ask. Where there are no sessions (Windows) only the command itself is
// stopped.
func (c *Cmd) KillGroup() *Cmd {
	c.group = true
	setSession(c.Cmd)
	return c
}

// EndGroup is KillGroup for a command that must leave nothing running: what is
// still in its group once it has ended is stopped too, however it ended. It
// returns c.
func (c *Cmd) EndGroup() *Cmd {
	c.endGroup = true
	return c.KillGroup()
}

// Run is exec.Cmd.Run with the package's errors.
func (c *Cmd) Run() error {
	return c.finish(c.Cmd.Run())
}

// Output is exec.Cmd.Output with the package's errors.
func (c *Cmd) Output() ([]byte, error) {
	out, err := c.Cmd.Output()
	return out, c.finish(err)
}

// CombinedOutput is exec.Cmd.CombinedOutput with the package's errors.
func (c *Cmd) CombinedOutput() ([]byte, error) {
	out, err := c.Cmd.CombinedOutput()
	return out, c.finish(err)
}

// Wait is exec.Cmd.Wait with the package's errors, for a command started with
// Start.
func (c *Cmd) Wait() error {
	return c.finish(c.Cmd.Wait())
}

// OutputCut reports whether the command ended well while something it left
// running still held its output, which was then closed: what was read may be
// only a part. Ask once the command has been waited for.
func (c *Cmd) OutputCut() bool {
	return c.outputCut
}

// abandonDelays is how many WaitDelays RunOrAbandon waits, after the end of the
// context, for the command: more than it takes to end one that can be killed.
const abandonDelays = 4

// RunOrAbandon is Run for a command that this process may not be allowed to
// kill, such as sudo, which runs as root. One that has not ended a while after
// its context did is left behind, and the context's error is returned. Give it
// files or nothing as output, since what runs on goes on writing.
func (c *Cmd) RunOrAbandon() error {
	return abandonAfter(c.ctx, abandonDelays*c.WaitDelay, c.Run)
}

// abandonAfter returns what run does, or the error of ctx if run has not
// returned within grace of its end.
func abandonAfter(ctx context.Context, grace time.Duration, run func() error) error {
	ended := make(chan error, 1)
	go func() { ended <- run() }()
	select {
	case err := <-ended:
		return err
	case <-ctx.Done():
	}
	select {
	case err := <-ended:
		return err
	case <-time.After(grace):
		return ctx.Err()
	}
}

// interrupt is what exec.Cmd calls when the context ends.
func (c *Cmd) interrupt() error {
	signal := syscall.SIGKILL
	if c.terminate {
		signal = syscall.SIGTERM
	}
	return signalProcess(c.Process, signal, c.group)
}

// finish turns the error of a command that has ended into the package's.
func (c *Cmd) finish(err error) error {
	if c.endGroup && c.Process != nil {
		// Asked first, as at the end of the context.
		_ = c.interrupt()
		c.killLeftovers()
	}
	if err == nil {
		return nil
	}
	if ctxErr := c.ctx.Err(); ctxErr != nil {
		c.killLeftovers()
		return ctxErr
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		c.outputCut = true
		return nil
	}
	return err
}

// killLeftovers waits for what is left of an interrupted group to end, and
// kills it once WaitDelay has passed: os/exec does either only for the command
// itself. What still ran could undo what the caller does next.
func (c *Cmd) killLeftovers() {
	if !c.group || c.Process == nil || c.groupEnds() {
		return
	}
	_ = signalProcess(c.Process, syscall.SIGKILL, true)
	c.groupEnds()
}

// groupEnds waits up to WaitDelay for the group to be gone.
func (c *Cmd) groupEnds() bool {
	for deadline := time.Now().Add(c.WaitDelay); ; time.Sleep(pollInterval) {
		if groupGone(c.Process) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

// Interrupted reports whether err says that a context ended a command, by
// deadline or by cancellation. The command then gave no answer: do not read its
// failure as one, as in taking a ref to be missing.
func Interrupted(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// StoppedAfter adds to err how long the command had, when it was stopped for
// taking longer than timeout. ctx is the context from which the caller derived
// the one with the deadline: if that has ended, or nothing stopped the command,
// err is returned as it is.
func StoppedAfter(ctx context.Context, timeout time.Duration, err error) error {
	if ctx.Err() != nil || !Interrupted(err) {
		return err
	}
	return fmt.Errorf("stopped after %s: %w", timeout, err)
}

// Signaled reports whether err says that a signal ended the command: one sent to
// it by someone else, such as Ctrl-C at the terminal, since the end of the
// context is reported as Interrupted.
func Signaled(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && !exit.Exited()
}
