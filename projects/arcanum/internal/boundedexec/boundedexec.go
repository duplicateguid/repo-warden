// Package boundedexec starts subprocesses that cannot hang their caller. Code
// that waits for another program builds the command here rather than with
// os/exec, and execguard fails a package that does otherwise.
//
//	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
//	defer cancel()
//	cmd := boundedexec.Command(ctx, "helm", "list")
//	cmd.Dir = dir
//	out, err := cmd.Output()
//
// # The deadline is the caller's
//
// Command applies no deadline of its own, because only the caller knows whether
// ten seconds or ten minutes is right. A context without one bounds nothing:
// give it a deadline, or have a reason why cancellation alone is enough.
//
// # Why a context alone is not enough
//
// A context kills only the process that was started. Output is read until every
// copy of the pipe is closed, and a grandchild that inherited it (a credential
// helper, a pager, a background job of a shell) keeps it open, so the call does
// not return although its context has ended. Command therefore always sets
// WaitDelay, which closes the pipes DefaultWaitDelay after the process exits or
// the context ends, whichever is first.
//
// # Ending the command
//
// By default the process is killed outright when its context ends. Two options,
// set before the command starts, change that:
//
//   - TerminateFirst asks it to stop (SIGTERM) and kills it only if it has not
//     after WaitDelay. For a program that cleans up, as git removes its lock
//     files.
//   - KillGroup makes that apply to everything the command started as well, and
//     returns only once all of it has ended. For a shell or any other program
//     whose children do the work.
//
// # Errors
//
// Run, Output, CombinedOutput and Wait return
//
//   - the context's error when it ended the command, not "signal: killed", so
//     that Interrupted and errors.Is work;
//   - nil when the command succeeded and only a grandchild held the pipe
//     (exec.ErrWaitDelay): the work is done and its output is complete;
//   - otherwise what os/exec returned, such as an *exec.ExitError.
//
// None of them adds the command's name or output: the caller knows what it was
// doing. Output that was read is returned with an error too. StoppedAfter adds
// how long the command had.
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
	if err == nil {
		return nil
	}
	if ctxErr := c.ctx.Err(); ctxErr != nil {
		c.killLeftovers()
		return ctxErr
	}
	if errors.Is(err, exec.ErrWaitDelay) {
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
