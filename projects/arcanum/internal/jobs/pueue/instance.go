package pueue

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"udit.ca/arcanum/internal/atomicfile"
	"udit.ca/arcanum/internal/boundedexec"
)

const (
	// dirPerm keeps other users out: pueued makes its state file and the logs
	// readable to everyone.
	dirPerm  = 0o700
	filePerm = 0o600

	unitPrefix = "arcanum-pueued-"
	// systemdRuntimeDir is there when systemd is the init system, as
	// sd_booted(3) says.
	systemdRuntimeDir = "/run/systemd/system"
	// flagNoExpand stops the service manager from expanding variables, that is
	// rewriting "$", in the command of a service. systemd 254 added the option;
	// an older one expands too, and its systemd-run rejects the option.
	flagNoExpand = "--expand-environment=no"

	// noAliases is an alias file without any.
	noAliases = "{}\n"
)

// instancePaths are the files of an instance.
type instancePaths struct {
	config, aliases    string
	state, run, socket string
	taskLogs           string
}

func (c *Client) paths() instancePaths {
	state, run := filepath.Join(c.dir, "state"), filepath.Join(c.dir, "run")
	return instancePaths{
		config:   filepath.Join(c.dir, "pueue.yml"),
		aliases:  filepath.Join(c.dir, "aliases.yml"),
		state:    state,
		run:      run,
		socket:   filepath.Join(run, "pueue.sock"),
		taskLogs: filepath.Join(state, "task_logs"),
	}
}

// settings is pueue's configuration file. A path that it does not name is taken
// from the user's own pueue: without alias_file, the user's aliases would
// rewrite the command of a task.
type settings struct {
	Shared sharedSettings `yaml:"shared"`
}

type sharedSettings struct {
	StateDir      string `yaml:"pueue_directory"`
	RuntimeDir    string `yaml:"runtime_directory"`
	AliasFile     string `yaml:"alias_file"`
	UseUnixSocket bool   `yaml:"use_unix_socket"`
	SocketPath    string `yaml:"unix_socket_path"`
}

// Ensure has the instance running: it checks the version, writes the
// configuration, and starts pueued unless it answers already. Queued tasks may
// still be waiting then, as a pueued that was stopped comes back with its
// groups paused: see StartGroup.
func (c *Client) Ensure(ctx context.Context) error {
	c.starting.Lock()
	defer c.starting.Unlock()
	if _, err := c.Version(ctx); err != nil {
		return err
	}
	if err := c.writeInstance(); err != nil {
		return fmt.Errorf("setting up pueue: %w", err)
	}
	_, err := c.Status(ctx)
	if err == nil || boundedexec.Interrupted(err) || errors.Is(err, errUnreadableStatus) {
		// Any of these but the first is a pueued that runs and is in trouble,
		// which another one would not help.
		return err
	}
	if _, err := c.versionOf(ctx, daemonName); err != nil {
		return err
	}
	if err := c.removeStalePidFile(); err != nil {
		return fmt.Errorf("removing the pid file of an earlier pueued: %w", err)
	}
	return c.awaitReady(ctx, c.start(ctx))
}

// writeInstance makes the instance's directories and configuration.
func (c *Client) writeInstance() error {
	paths := c.paths()
	for _, dir := range []string{c.dir, paths.state, paths.run} {
		if err := os.MkdirAll(dir, dirPerm); err != nil {
			return err
		}
		// One that was there may be open to others.
		if err := os.Chmod(dir, dirPerm); err != nil {
			return err
		}
	}
	data, err := yaml.Marshal(settings{Shared: sharedSettings{
		StateDir:      paths.state,
		RuntimeDir:    paths.run,
		AliasFile:     paths.aliases,
		UseUnixSocket: true,
		SocketPath:    paths.socket,
	}})
	if err != nil {
		return err
	}
	if err := atomicfile.Write(paths.aliases, []byte(noAliases), filePerm); err != nil {
		return err
	}
	return atomicfile.Write(paths.config, data, filePerm)
}

// start starts pueued so that it outlives this process. Success does not mean
// that pueued runs, nor failure that it does not: another process may have
// started it at the same time.
func (c *Client) start(ctx context.Context) error {
	if !c.hasSystemd() {
		return c.startInSession(ctx)
	}
	path, err := lookPath(daemonName, allowedEnv(c.environ()))
	if err != nil {
		return err
	}
	_, err = c.output(ctx, c.dir, systemdRunName, c.unitArgs(path)...)
	return err
}

// unitArgs are the arguments of systemd-run that start the pueued at path as a
// service of its own. A child of Arcanum's service would be killed with it, and
// in a scope, unlike in a service, tasks would outlive a pueued that was killed.
func (c *Client) unitArgs(path string) []string {
	// By default one task that runs out of memory would stop pueued, and every
	// other task with it.
	args := []string{"--user", "--collect", "--quiet", "--property=OOMPolicy=continue", "--unit=" + c.unitName()}
	command := []string{path, flagConfig, c.paths().config}
	if slices.ContainsFunc(command, func(arg string) bool { return strings.Contains(arg, "$") }) {
		args = append(args, flagNoExpand)
	}
	return append(append(args, "--"), command...)
}

// unitName is one name for each instance, so that systemd refuses to start the
// same one twice but an instance elsewhere has its own.
func (c *Client) unitName() string {
	sum := sha256.Sum256([]byte(c.dir))
	return fmt.Sprintf("%s%x", unitPrefix, sum[:4])
}

// unitNote names the unit that pueued was started as, for an error: what a
// pueued that ended had to say is in the journal of that unit.
func (c *Client) unitNote() string {
	if !c.hasSystemd() {
		return ""
	}
	return " (systemd unit " + c.unitName() + ")"
}

// startInSession starts pueued in the background, in a session of its own:
// -d alone leaves it in that of this process. pueued goes on holding
// the output it was given, so it gets none.
func (c *Client) startInSession(ctx context.Context) error {
	args := []string{flagConfig, c.paths().config, "-d"}
	return c.bounded(ctx, c.dir, daemonName, args, func(cmd *boundedexec.Cmd) error {
		return cmd.KillGroup().Run()
	})
}

// awaitReady waits for pueued to answer. If it does not, startErr is the reason
// when there is one.
func (c *Client) awaitReady(ctx context.Context, startErr error) error {
	waiting, cancel := context.WithTimeout(ctx, c.readyTimeout)
	defer cancel()
	ticker := time.NewTicker(readyPoll)
	defer ticker.Stop()
	for {
		_, err := c.Status(waiting)
		if err == nil {
			return nil
		}
		select {
		case <-waiting.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if startErr != nil {
				err = startErr
			}
			return fmt.Errorf("starting pueued%s: %w", c.unitNote(), err)
		case <-ticker.C:
		}
	}
}

func systemdBooted() bool {
	info, err := os.Stat(systemdRuntimeDir)
	return err == nil && info.IsDir()
}

// logPath is the file that pueued writes the output of a task to.
func (c *Client) logPath(taskID int) string {
	return filepath.Join(c.paths().taskLogs, strconv.Itoa(taskID)+".log")
}
