// Package pueue runs Arcanum's own instance of pueue, the task queue that
// background jobs run in. It is the only code that knows pueue.
//
// The instance has its configuration, socket and state in one directory that
// only the user can read, so the queue the user may have is never touched. A
// task is always `arc job run <id>` and is found again by that id, which is its
// label: pueue gives the number of a task out again once it has been removed.
//
// Entry points: New, then Ensure before anything else.
package pueue

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	clientName     = "pueue"
	daemonName     = "pueued"
	systemdRunName = "systemd-run"

	flagConfig = "--config"

	// commandTimeout is for one call of a program, which answers at once
	// unless pueued hangs.
	commandTimeout = 10 * time.Second
	// readyTimeout is for a pueued that was started to answer.
	readyTimeout = 5 * time.Second
	readyPoll    = 50 * time.Millisecond

	// maxErrorText is how much of what a program wrote to its standard error
	// goes into an error.
	maxErrorText = 500
	// errorLocation heads the part of pueue's errors that says where in its
	// source they arose.
	errorLocation = "\nLocation:"
)

// ansiSequence is a terminal control sequence, such as pueue colours its errors
// with.
var ansiSequence = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")

var (
	// ErrNotInstalled says that pueue or pueued is not on the PATH.
	ErrNotInstalled = errors.New("not installed")
	// ErrUnsupportedVersion says that the installed pueue is outside the
	// supported range.
	ErrUnsupportedVersion = errors.New("unsupported version")
	// ErrNoTask says that no task belongs to the job asked for.
	ErrNoTask = errors.New("the job has no task")
	// ErrNotRunning says that a task has not started, or has ended.
	ErrNotRunning = errors.New("the task is not running")
	// ErrRunning says that a task runs or is paused, and so cannot be removed.
	ErrRunning = errors.New("the task is running")
	// ErrNoLog says that a task has written no output file yet.
	ErrNoLog = errors.New("the task has no log")
	// ErrBadOffset says that an offset is not within the log of a task.
	ErrBadOffset = errors.New("offset outside the log")
)

// Client talks to one instance of pueue. It is safe for concurrent use.
type Client struct {
	dir     string
	arcPath string

	// Replaced in tests.
	environ        func() []string
	hasSystemd     func() bool
	commandTimeout time.Duration
	readyTimeout   time.Duration
	procDir        string

	// starting is held while the instance is set up and started.
	starting sync.Mutex
	// tasks is held from looking a task up to acting on its number, and while
	// tasks are removed or added, which gives numbers out again. It covers
	// this Client only, not other processes.
	tasks sync.Mutex
}

// New returns the Client of the instance under the configuration directory.
// arcPath is the absolute path of the arc binary that tasks run.
func New(arcPath string) *Client {
	return NewWithDir(filepath.Join(config.ConfigDir(), clientName), arcPath)
}

// NewWithDir returns a Client of the instance in dir, an absolute path.
func NewWithDir(dir, arcPath string) *Client {
	return &Client{
		dir:            dir,
		arcPath:        arcPath,
		environ:        func() []string { return shellenv.CommandEnv(shellenv.ExpandedPath()) },
		hasSystemd:     systemdBooted,
		commandTimeout: commandTimeout,
		readyTimeout:   readyTimeout,
		procDir:        procDir,
	}
}

// pueue runs the pueue client against the instance and returns what it printed.
func (c *Client) pueue(ctx context.Context, args ...string) ([]byte, error) {
	args = append([]string{flagConfig, c.paths().config}, args...)
	return c.output(ctx, c.dir, clientName, args...)
}

// output runs a program in dir, with the allow-listed environment only, and
// returns its standard output. That may hold the environment of tasks, so it is
// never part of the error.
func (c *Client) output(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	var out []byte
	err := c.bounded(ctx, dir, name, args, func(cmd *boundedexec.Cmd) (err error) {
		out, err = cmd.Output()
		return err
	})
	return out, err
}

// bounded has run run the program name, with the environment and the deadline
// that everything started here gets.
func (c *Client) bounded(ctx context.Context, dir, name string, args []string, run func(*boundedexec.Cmd) error) error {
	env := allowedEnv(c.environ())
	path, err := lookPath(name, env)
	if err != nil {
		return err
	}
	bounded, cancel := context.WithTimeout(ctx, c.commandTimeout)
	defer cancel()
	cmd := boundedexec.Command(bounded, path, args...)
	cmd.Dir = dir
	cmd.Env = env
	if err := boundedexec.StoppedAfter(ctx, c.commandTimeout, run(cmd)); err != nil {
		return fmt.Errorf("%s: %w%s", name, err, errorText(err))
	}
	return nil
}

func lookPath(name string, env []string) (string, error) {
	path, err := shellenv.LookPath(name, lookupEnv(env, envPath))
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, ErrNotInstalled)
	}
	return path, nil
}

// errorText is what a failed program wrote to its standard error, to follow the
// error itself.
func errorText(err error) string {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return ""
	}
	text := plainText(string(exit.Stderr))
	if text == "" {
		return ""
	}
	if len(text) > maxErrorText {
		text = text[:maxErrorText]
	}
	return ": " + strings.ToValidUTF8(text, "")
}

// plainText is what a program wrote about an error, on one line, without colours
// and without the place in pueue's source where it arose: it is shown to the
// user.
func plainText(stderr string) string {
	text := ansiSequence.ReplaceAllString(stderr, "")
	text, _, _ = strings.Cut(text, errorLocation)
	return strings.Join(strings.Fields(text), " ")
}
