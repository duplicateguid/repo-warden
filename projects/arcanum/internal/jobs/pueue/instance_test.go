package pueue

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"udit.ca/arcanum/internal/config"
)

func TestNewUsesTheConfigDirectory(t *testing.T) {
	c := New(testArc)
	if want := filepath.Join(config.ConfigDir(), "pueue"); c.dir != want {
		t.Errorf("dir = %s, want %s", c.dir, want)
	}
	if env := c.environ(); lookupEnv(env, envPath) == "" {
		t.Errorf("no PATH in %v", env)
	}
	// Whatever the answer, it must not fail on a machine without systemd.
	_ = c.hasSystemd()
}

// Without its own stand-ins, the package must reach only those that fail.
func TestDefaultClientReachesNoRealPueue(t *testing.T) {
	c := New(testArc)
	if _, err := c.Version(t.Context()); err == nil || !strings.Contains(err.Error(), "not available to tests") {
		t.Errorf("Version() = %v, want the stand-in's failure", err)
	}
}

// Every path that pueue would otherwise take from the user's own set-up has to
// be named, and lie in the instance.
func TestJ4_TheInstanceTakesNothingFromTheUsersPueue(t *testing.T) {
	c, _ := newFake(t)
	// A directory that is open to others is closed.
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := c.writeInstance(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(c.dir, "pueue.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string]any
	if err := yaml.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"pueue_directory":   filepath.Join(c.dir, "state"),
		"runtime_directory": filepath.Join(c.dir, "run"),
		"alias_file":        filepath.Join(c.dir, "aliases.yml"),
		"unix_socket_path":  filepath.Join(c.dir, "run", "pueue.sock"),
		"use_unix_socket":   true,
	}
	if len(got) != 1 || len(got["shared"]) != len(want) {
		t.Errorf("configuration = %v", got)
	}
	for key, value := range want {
		if got["shared"][key] != value {
			t.Errorf("%s = %v, want %v", key, got["shared"][key], value)
		}
	}
	modes := map[string]os.FileMode{
		"": 0o700, "state": 0o700, "run": 0o700, "pueue.yml": 0o600, "aliases.yml": 0o600,
	}
	for name, mode := range modes {
		info, err := os.Stat(filepath.Join(c.dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != mode {
			t.Errorf("%q has mode %o, want %o", name, info.Mode().Perm(), mode)
		}
	}
}

// The queue that the user may have is the one of a call that names no configuration.
func TestJ4_EveryCallNamesTheInstance(t *testing.T) {
	c, f := newFake(t)
	f.write(statusFile, statusJSON(taskJSON(3, `"ran"`, runningTask), taskJSON(4, `"waits"`, queuedTask)))
	ctx := t.Context()
	if err := c.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	// Whether they succeed is for other tests. What counts is what they call.
	_ = c.EnsureGroup(ctx, "other", 2)
	_ = c.StartGroup(ctx, GroupCommands)
	_, _ = c.Add(ctx, GroupCommands, "abc")
	_ = c.Terminate(ctx, "ran")
	_ = c.Kill(ctx, "ran")
	_ = c.Remove(ctx, "waits")
	_, _ = c.OpenLog(ctx, "ran", 0)
	_ = c.Running(ctx)

	var did []string
	for _, call := range f.calls() {
		if call[0] != clientName || call[1] == "--version" {
			continue
		}
		if call[1] != flagConfig || call[2] != c.paths().config {
			t.Errorf("%q does not name the instance", call)
			continue
		}
		did = append(did, call[3])
	}
	for _, want := range []string{"status", "group", "start", "add", "kill", "remove"} {
		if !slices.Contains(did, want) {
			t.Errorf("%q was not called: %q", want, did)
		}
	}
}

func TestEnsureReportsASetUpThatFails(t *testing.T) {
	c, f := newFake(t)
	f.write("file", "")
	c.dir = filepath.Join(f.home, "file", "instance")
	if err := c.Ensure(t.Context()); err == nil || !strings.Contains(err.Error(), "setting up pueue") {
		t.Errorf("Ensure() = %v", err)
	}
}

func TestEnsureStartsPueued(t *testing.T) {
	tests := map[string]struct {
		systemd bool
		want    func(c *Client, f *fake) []string
	}{
		"as a transient service": {true, func(c *Client, f *fake) []string {
			return []string{
				systemdRunName, "--user", "--collect", "--quiet", "--property=OOMPolicy=continue",
				"--unit=" + c.unitName(),
				"--", filepath.Join(f.bin, daemonName), "--config", c.paths().config,
			}
		}},
		"in the background without systemd": {false, func(c *Client, _ *fake) []string {
			return []string{daemonName, "--config", c.paths().config, "-d"}
		}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c, f := newFake(t)
			c.hasSystemd = func() bool { return tt.systemd }
			// The second one finds it running.
			for range 2 {
				if err := c.Ensure(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			started := f.started()
			if len(started) != 1 || !slices.Equal(started[0], tt.want(c, f)) {
				t.Errorf("started = %q, want %q once", started, tt.want(c, f))
			}
		})
	}
}

// pueued keeps the output it is given for as long as it runs, so waiting for
// the end of a pipe would never return.
func TestStartInSessionDoesNotHoldTheOutput(t *testing.T) {
	c, f := newFake(t)
	f.program(daemonName, "#!/bin/sh\n[ -p /dev/stdout ] || [ -p /dev/stderr ] && touch \"$HOME/piped\"\nexit 0\n")
	if err := c.writeInstance(); err != nil {
		t.Fatal(err)
	}
	if err := c.startInSession(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.home, "piped")); err == nil {
		t.Error("pueued was given a pipe")
	}
}

// With -d alone pueued would stay in the session of this process, and end
// with it.
func TestStartInSessionLeavesTheSession(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("the session of a process is read from /proc")
	}
	c, f := newFake(t)
	f.program(daemonName, "#!/bin/sh\nread -r _ _ _ _ _ sid _ </proc/$$/stat\necho \"$$ $sid\" >\"$HOME/session\"\n")
	if err := c.writeInstance(); err != nil {
		t.Fatal(err)
	}
	if err := c.startInSession(t.Context()); err != nil {
		t.Fatal(err)
	}
	ids := strings.Fields(f.read("session"))
	if len(ids) != 2 || ids[0] != ids[1] {
		t.Errorf("process and session = %v, want a session of its own", ids)
	}
}

// A pueued that hangs is running: another is not started beside it.
func TestEnsureLeavesAHangingPueuedAlone(t *testing.T) {
	c, f := newFake(t)
	c.commandTimeout = time.Second
	f.program(clientName, fakeHeader+`if [ "$1" = --version ]; then cat "$HOME/pueue.version"; exit; fi
exec sleep 30
`)
	if err := c.Ensure(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Ensure() = %v, want a deadline", err)
	}
	if started := f.started(); len(started) > 0 {
		t.Errorf("started %v", started)
	}
}

func TestEnsureStartsOnceForConcurrentCallers(t *testing.T) {
	c, f := newFake(t)
	// Slow enough for every caller to ask before pueued answers. The starts
	// have a file of their own, as callers that do overlap mix up the calls.
	f.program(systemdRunName, "#!/bin/sh\necho >>\"$HOME/starts\"\nsleep 0.5\ntouch \"$HOME/running\"\n")
	var callers sync.WaitGroup
	for range 4 {
		callers.Go(func() {
			if err := c.Ensure(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	callers.Wait()
	if starts := strings.Count(f.read("starts"), "\n"); starts != 1 {
		t.Errorf("started pueued %d times, want once", starts)
	}
}

func TestStartErrorNamesTheUnit(t *testing.T) {
	for _, systemd := range []bool{true, false} {
		c, f := newFake(t)
		c.hasSystemd = func() bool { return systemd }
		c.readyTimeout = 100 * time.Millisecond
		// pueued starts and ends at once.
		f.program(systemdRunName, "#!/bin/sh\nexit 0\n")
		f.program(daemonName, "#!/bin/sh\n[ \"$1\" = --version ] && cat \"$HOME/pueued.version\"\nexit 0\n")
		err := c.Ensure(t.Context())
		if err == nil || strings.Contains(err.Error(), c.unitName()) != systemd {
			t.Errorf("Ensure() with systemd %v = %v", systemd, err)
		}
	}
}

// systemd refuses a second unit of the same name, and success of the start does
// not mean that pueued runs: only its answer counts.
func TestEnsureTrustsOnlyTheStatus(t *testing.T) {
	t.Run("a start that failed, of a pueued that runs", func(t *testing.T) {
		c, f := newFake(t)
		f.program(systemdRunName, "#!/bin/sh\ntouch \"$HOME/running\"\nexit 1\n")
		if err := c.Ensure(t.Context()); err != nil {
			t.Errorf("Ensure() = %v", err)
		}
	})
	t.Run("a start that worked, of a pueued that ended", func(t *testing.T) {
		c, f := newFake(t)
		c.readyTimeout = 100 * time.Millisecond
		f.program(systemdRunName, "#!/bin/sh\nexit 0\n")
		if err := c.Ensure(t.Context()); err == nil {
			t.Error("Ensure() succeeded")
		}
	})
	t.Run("a start that failed", func(t *testing.T) {
		c, f := newFake(t)
		c.readyTimeout = 100 * time.Millisecond
		f.write(deadFile, "")
		if err := c.Ensure(t.Context()); err == nil || !strings.Contains(err.Error(), "already loaded") {
			t.Errorf("Ensure() = %v, want the reason of the start", err)
		}
	})
}

func TestEnsureChecksPueued(t *testing.T) {
	c, f := newFake(t)
	f.write("pueued.version", "pueued 3.4.1\n")
	if err := c.Ensure(t.Context()); !errors.Is(err, ErrUnsupportedVersion) {
		t.Errorf("Ensure() = %v, want ErrUnsupportedVersion", err)
	}
	if started := f.started(); len(started) > 0 {
		t.Errorf("started %v", started)
	}
}

// A pueued that answers nonsense is running: another is not started.
func TestEnsureLeavesAnUnreadablePueuedAlone(t *testing.T) {
	c, f := newFake(t)
	f.write(runningFile, "")
	f.write(statusFile, "{}")
	if err := c.Ensure(t.Context()); !errors.Is(err, errUnreadableStatus) {
		t.Errorf("Ensure() = %v", err)
	}
	if started := f.started(); len(started) > 0 {
		t.Errorf("started %v", started)
	}
}

func TestEnsureStopsWithItsContext(t *testing.T) {
	c, _ := newFake(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := c.awaitReady(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("awaitReady() = %v", err)
	}
	if err := c.Ensure(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Ensure() = %v", err)
	}
}

func TestStartWithoutPueued(t *testing.T) {
	c, f := newFake(t)
	c.environ = func() []string { return []string{"HOME=" + f.home, "PATH=" + t.TempDir()} }
	for _, systemd := range []bool{true, false} {
		c.hasSystemd = func() bool { return systemd }
		if err := c.start(t.Context()); !errors.Is(err, ErrNotInstalled) {
			t.Errorf("start() with systemd %v = %v", systemd, err)
		}
	}
}

func TestUnitArgsKeepADollar(t *testing.T) {
	t.Parallel()
	plain := NewWithDir("/home/u/arcanum/pueue", testArc)
	if args := plain.unitArgs("/bin/pueued"); slices.Contains(args, flagNoExpand) {
		t.Errorf("unitArgs() = %v: older systemd does not know %s", args, flagNoExpand)
	}
	dollar := NewWithDir("/home/$u/arcanum/pueue", testArc)
	args := dollar.unitArgs("/bin/pueued")
	if i := slices.Index(args, flagNoExpand); i < 0 || i > slices.Index(args, "--") {
		t.Errorf("unitArgs() = %v, want %s among the options", args, flagNoExpand)
	}
	if plain.unitName() == dollar.unitName() {
		t.Error("two instances share a unit name")
	}
}
