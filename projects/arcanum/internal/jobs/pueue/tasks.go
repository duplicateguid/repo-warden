package pueue

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Group is a queue with its own limit on how many tasks run at once.
type Group string

const (
	// GroupCommands is for commands and cantrips.
	GroupCommands Group = "arcanum"
	// GroupAgents is for agent jobs, so that a command never waits for one.
	GroupAgents Group = "arcanum-agents"
)

const flagGroup = "--group="

// jobID is what may go into a command line as the id of a job.
var jobID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// EnsureGroup makes a group that runs up to parallel tasks at once, or changes
// the limit of the one there is. A paused group stays paused.
func (c *Client) EnsureGroup(ctx context.Context, group Group, parallel int) error {
	if parallel < 1 {
		// Zero means no limit to pueue.
		return fmt.Errorf("group %s: a limit of %d tasks is not positive", group, parallel)
	}
	status, err := c.Status(ctx)
	if err != nil {
		return err
	}
	limit := strconv.Itoa(parallel)
	current, exists := status.Groups[group]
	switch {
	case !exists:
		_, err = c.pueue(ctx, "group", "add", "--parallel="+limit, string(group))
	case current.Parallel != parallel:
		_, err = c.pueue(ctx, "parallel", flagGroup+string(group), limit)
	}
	return err
}

// StartGroup lets a paused group start its tasks again.
func (c *Client) StartGroup(ctx context.Context, group Group) error {
	_, err := c.pueue(ctx, "start", flagGroup+string(group))
	return err
}

// Add queues `arc job run <id>` in a group and returns the number of the task.
// The version is checked again first, as pueue may have been updated since
// Ensure. After an error the task may still have been added: Status has it.
func (c *Client) Add(ctx context.Context, group Group, id string) (int, error) {
	if err := checkJobID(id); err != nil {
		return 0, err
	}
	if !filepath.IsAbs(c.arcPath) {
		return 0, fmt.Errorf("the path of arc, %q, is not absolute", c.arcPath)
	}
	if _, err := c.Version(ctx); err != nil {
		return 0, err
	}
	c.tasks.Lock()
	defer c.tasks.Unlock()
	// pueue joins the arguments into a line for sh. --escape quotes them, for
	// the path of arc.
	out, err := c.pueue(ctx, "add", "--print-task-id", "--escape",
		flagGroup+string(group), "--label="+id, "--", c.arcPath, "job", "run", id)
	if err != nil {
		return 0, err
	}
	taskID, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0, errors.New("pueue add printed no task id")
	}
	return taskID, nil
}

// Terminate asks the running task of a job to end, with SIGTERM. pueue then
// passes over its own handling of the task, so what it says afterwards about how
// the task ended means nothing. It fails as Kill does.
func (c *Client) Terminate(ctx context.Context, id string) error {
	return c.kill(ctx, id, "--signal=sigterm")
}

// Kill kills the running or paused task of a job. It is a plain `pueue kill`,
// which gives the task no chance to clean up: see Terminate. It fails with
// ErrNoTask if there is none and with ErrNotRunning for one that is still queued
// or has ended.
func (c *Client) Kill(ctx context.Context, id string) error {
	return c.kill(ctx, id)
}

func (c *Client) kill(ctx context.Context, id string, flags ...string) error {
	c.tasks.Lock()
	defer c.tasks.Unlock()
	task, err := c.task(ctx, id)
	if err != nil {
		return err
	}
	if !task.State.Active() {
		return ErrNotRunning
	}
	args := append([]string{"kill"}, flags...)
	_, err = c.pueue(ctx, append(args, strconv.Itoa(task.ID))...)
	return err
}

// Remove removes the task of a job, queued or ended, and deletes its log. It
// fails with ErrNoTask if there is none, and with ErrRunning for one that runs or
// is paused, also if it only started meanwhile.
func (c *Client) Remove(ctx context.Context, id string) error {
	c.tasks.Lock()
	defer c.tasks.Unlock()
	task, err := c.task(ctx, id)
	if err != nil {
		return err
	}
	if task.State.Active() {
		return ErrRunning
	}
	_, removeErr := c.pueue(ctx, "remove", strconv.Itoa(task.ID))
	// pueue leaves a task alone that has started since, which need not show in
	// its exit code.
	switch task, err := c.task(ctx, id); {
	case errors.Is(err, ErrNoTask):
		return nil
	case err != nil:
		return errors.Join(removeErr, err)
	case task.State.Active():
		return ErrRunning
	case removeErr != nil:
		return removeErr
	}
	return errors.New("pueue did not remove the task")
}

// OpenLog opens the output of a job's task, standard output and error in one,
// from a byte offset on. While the task runs, a read at io.EOF finds more later.
// The log stays readable until it is closed, even if the task is removed
// meanwhile. It fails with ErrNoLog for a task that has not started and with
// ErrBadOffset for an offset that is negative or past the end.
//
// The log is read as a file since `pueue log` has no offset, and gives up on
// output that is not UTF-8.
func (c *Client) OpenLog(ctx context.Context, id string, offset int64) (io.ReadSeekCloser, error) {
	c.tasks.Lock()
	defer c.tasks.Unlock()
	task, err := c.task(ctx, id)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(c.logPath(task.ID))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoLog
	}
	if err != nil {
		return nil, err
	}
	if err := seekWithin(file, offset); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// seekWithin moves to offset, which must not be past the end: reading there
// would skip what is written next.
func seekWithin(file *os.File, offset int64) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if offset < 0 || offset > info.Size() {
		return fmt.Errorf("%w: %d in a log of %d bytes", ErrBadOffset, offset, info.Size())
	}
	_, err = file.Seek(offset, io.SeekStart)
	return err
}

// task finds the task of a job by its label.
func (c *Client) task(ctx context.Context, id string) (Task, error) {
	if err := checkJobID(id); err != nil {
		return Task{}, err
	}
	status, err := c.Status(ctx)
	if err != nil {
		return Task{}, err
	}
	task, ok := status.Task(id)
	if !ok {
		return Task{}, ErrNoTask
	}
	return task, nil
}

func checkJobID(id string) error {
	if !jobID.MatchString(id) {
		return fmt.Errorf("invalid job id %q", id)
	}
	return nil
}
