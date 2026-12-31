package pueue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testArc     = "/opt/arc tools/arc"
	testVersion = "4.0.5"

	// Files that the stand-ins read and write in their home directory, the one
	// place that the allow-listed environment tells them.
	callsFile   = "calls"
	envFile     = "env"
	runningFile = "running"
	statusFile  = "status.json"
	deadFile    = "dead"
	brokenFile  = "broken"
)

// The stand-ins log their arguments, one to a line. pueue answers only while
// the running file is there, which pueued and systemd-run make.
const (
	fakeHeader = `#!/bin/sh
{ echo "${0##*/}"; for arg; do echo "  $arg"; done; } >>"$HOME/calls"
`
	fakeClient = fakeHeader + `env >"$HOME/env"
if [ "$1" = --version ]; then cat "$HOME/pueue.version"; exit; fi
if [ ! -f "$HOME/running" ]; then echo "no daemon" >&2; exit 1; fi
case "$3" in
status) cat "$HOME/status.json" ;;
add) cat "$HOME/added" ;;
esac
if [ -f "$HOME/broken" ] && [ "$3" != status ]; then cat "$HOME/broken" >&2; exit 1; fi
`
	fakeStart = `if [ -f "$HOME/dead" ]; then echo "was already loaded" >&2; exit 1; fi
touch "$HOME/running"
`
	fakeDaemon = fakeHeader + `if [ "$1" = --version ]; then cat "$HOME/pueued.version"; exit; fi
` + fakeStart
	fakeSystemdRun = fakeHeader + fakeStart
)

const emptyStatus = `{"tasks":{},"groups":{"default":{"status":"Running","parallel_tasks":1}}}`

// fake is a machine with stand-ins for pueue, pueued and systemd-run.
type fake struct {
	t    *testing.T
	home string
	bin  string
}

// newFake returns a Client that reaches only stand-ins, on a machine with
// systemd where pueued does not run yet.
func newFake(t *testing.T) (*Client, *fake) {
	t.Helper()
	f := &fake{t: t, home: t.TempDir(), bin: t.TempDir()}
	f.program(clientName, fakeClient)
	f.program(daemonName, fakeDaemon)
	f.program(systemdRunName, fakeSystemdRun)
	f.write("pueue.version", "pueue "+testVersion+"\n")
	f.write("pueued.version", "pueued "+testVersion+"\n")
	f.write(statusFile, emptyStatus)
	f.write("added", "7\n")

	c := NewWithDir(filepath.Join(t.TempDir(), "instance"), testArc)
	c.hasSystemd = func() bool { return true }
	c.readyTimeout = 5 * time.Second
	c.environ = f.environ
	return c, f
}

// newRunning returns a Client whose instance is up, with no calls logged yet.
func newRunning(t *testing.T, status string) (*Client, *fake) {
	t.Helper()
	c, f := newFake(t)
	f.write(runningFile, "")
	f.write(statusFile, status)
	if err := c.writeInstance(); err != nil {
		t.Fatal(err)
	}
	return c, f
}

func (f *fake) environ() []string {
	// The stand-ins of testenv, which fail, follow on the PATH.
	return []string{"HOME=" + f.home, envPath + "=" + f.bin + string(os.PathListSeparator) + os.Getenv(envPath)}
}

func (f *fake) program(name, script string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.bin, name), []byte(script), 0o755); err != nil { //nolint:gosec // it has to be executable
		f.t.Fatal(err)
	}
}

func (f *fake) write(name, content string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.home, name), []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fake) read(name string) string {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.home, name))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

// calls returns each logged command line as its arguments, the program first.
func (f *fake) calls() [][]string {
	f.t.Helper()
	var calls [][]string
	for line := range strings.Lines(f.read(callsFile)) {
		line = strings.TrimSuffix(line, "\n")
		if arg, ok := strings.CutPrefix(line, "  "); ok {
			calls[len(calls)-1] = append(calls[len(calls)-1], arg)
			continue
		}
		calls = append(calls, []string{line})
	}
	return calls
}

// started returns the command lines that started pueued.
func (f *fake) started() [][]string {
	f.t.Helper()
	var started [][]string
	for _, call := range f.calls() {
		if call[0] != clientName && call[1] != "--version" {
			started = append(started, call)
		}
	}
	return started
}
