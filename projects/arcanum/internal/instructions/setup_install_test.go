package instructions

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
)

// installWait bounds what a test waits for.
const installWait = 20 * time.Second

// addsPlugin is a stand-in for Claude Code that records its arguments and
// installs the plugin.
const addsPlugin = `echo "$@" >> "$HOME/calls"
mkdir -p "$HOME/.claude/plugins"
echo "ran $2"
[ "$2" = install ] && echo '` + installedOK + `' > "$HOME/.claude/plugins/installed_plugins.json"
exit 0`

// linksRules is a stand-in for the playbook's install script.
const linksRules = `target=${1#--target=}
for rule in async-execution code-quality planning pr-hygiene-and-git-safety todo-discipline; do
  echo "link: $rule"
  [ "$2" = --dry-run ] && continue
  mkdir -p "$target/rules" && echo x > "$target/rules/$rule.md"
done`

// installFixture is an installer, and a host whose background work the test
// waits for.
type installFixture struct {
	setupFixture
	installer *SetupInstaller
	opts      SetupOptions
	host      SetupHost
	work      *sync.WaitGroup
	rebuilt   *int
	held      *[]string
}

func newInstallFixture(t *testing.T) installFixture {
	t.Helper()
	f := installFixture{
		setupFixture: newSetupFixture(t), installer: NewSetupInstaller(),
		work: &sync.WaitGroup{}, rebuilt: new(int), held: &[]string{},
	}
	f.installer.waitDelay = 100 * time.Millisecond
	f.opts = f.options()
	f.opts.Env = append(f.opts.Env, "HOME="+f.home)
	ctx, cancel := context.WithTimeout(context.Background(), installWait)
	f.host = SetupHost{
		Context: ctx,
		Go:      func(fn func()) bool { f.work.Go(fn); return true },
		Hold: func(_ context.Context, path string) (func(), error) {
			*f.held = append(*f.held, path)
			return func() { *f.held = append(*f.held, "released") }, nil
		},
		Rebuild: func(context.Context) { *f.rebuilt++ },
	}
	t.Cleanup(func() { cancel(); f.work.Wait() })
	return f
}

func (f installFixture) preview(id string) SetupPreview {
	f.t.Helper()
	preview, err := f.installer.Preview(f.host.Context, f.opts, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return preview
}

func (f installFixture) start(id string) {
	f.t.Helper()
	install, err := f.installer.Install(f.host, f.opts, id)
	if err != nil {
		f.t.Fatal(err)
	}
	if install.ID != id || install.State != SetupRunning || install.Output == nil {
		f.t.Fatalf("install = %+v, want it running", install)
	}
}

// end waits for the install and returns what came of it.
func (f installFixture) end(id string) SetupInstall {
	f.t.Helper()
	f.work.Wait()
	install, err := f.installer.Status(id)
	if err != nil {
		f.t.Fatal(err)
	}
	return install
}

// waitFor waits until the install has printed line.
func (f installFixture) waitFor(id, line string) {
	f.t.Helper()
	for f.host.Context.Err() == nil {
		if install, err := f.installer.Status(id); err == nil && slices.Contains(install.Output, line) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.t.Fatalf("%s never printed %q", id, line)
}

func TestInstallPlugin(t *testing.T) {
	f := newInstallFixture(t)
	f.tool(claudeProgram, addsPlugin)

	preview := f.preview(pluginName)
	if len(preview.Commands) != 2 || preview.Script != "" || preview.Error != "" || preview.Output == nil {
		t.Errorf("preview = %+v", preview)
	}
	if _, err := os.Stat(filepath.Join(f.home, "calls")); !os.IsNotExist(err) {
		t.Fatalf("the preview ran something: %v", err)
	}
	if before, err := f.installer.Status(pluginName); err != nil || before.State != SetupIdle || before.Output == nil {
		t.Errorf("status before = %+v, %v", before, err)
	}

	f.start(pluginName)
	install := f.end(pluginName)
	if install.State != SetupSucceeded || install.Error != "" || !slices.Equal(install.Output, []string{"ran marketplace", "ran install"}) {
		t.Errorf("install = %+v", install)
	}
	calls, err := os.ReadFile(filepath.Join(f.home, "calls"))
	want := "plugin marketplace add anthropics/claude-plugins-official\nplugin install claude-md-management@claude-plugins-official\n"
	if err != nil || string(calls) != want {
		t.Errorf("calls = %q, %v", calls, err)
	}
	if *f.rebuilt != 1 || len(*f.held) != 0 {
		t.Errorf("rebuilt %d times, held %q", *f.rebuilt, *f.held)
	}
	if _, err := f.installer.Install(f.host, f.opts, pluginName); !errors.Is(err, ErrNotInstallable) {
		t.Errorf("installing it again = %v", err)
	}
}

func TestInstallPlaybook(t *testing.T) {
	f := newInstallFixture(t)
	f.python()
	root := f.checkout(linksRules)
	f.opts.Playbooks = []string{root}

	preview := f.preview(playbookID)
	if preview.Script != filepath.Join(root, "playbook", "install.py") || len(preview.Output) != 5 || preview.Error != "" {
		t.Fatalf("preview = %+v", preview)
	}
	if row := f.row(f.opts, playbookID); row.Detail != detailNotInstalled {
		t.Fatalf("the preview installed something: %+v", row)
	}
	f.start(playbookID)
	if install := f.end(playbookID); install.State != SetupSucceeded || !slices.Equal(install.Output, preview.Output) {
		t.Errorf("install = %+v", install)
	}
	if want := []string{root, "released"}; !slices.Equal(*f.held, want) {
		t.Errorf("held = %q, want %q", *f.held, want)
	}
}

func TestInstallFailures(t *testing.T) {
	const fails, silent = "echo no network; exit 3", "exit 0"
	tests := []struct {
		name, script string
		prepare      func(f *installFixture)
		want         string
	}{
		{"exits with an error", fails, nil, "claude: exit status 3"},
		{"installs nothing", silent, nil, "still missing: not installed"},
		{"takes too long", "sleep 30", func(f *installFixture) { f.installer.timeout = 50 * time.Millisecond }, "stopped after 50ms"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newInstallFixture(t)
			f.tool(claudeProgram, tt.script)
			if tt.prepare != nil {
				tt.prepare(&f)
			}
			f.preview(pluginName)
			f.start(pluginName)
			install := f.end(pluginName)
			if install.State != SetupFailed || !strings.Contains(install.Error, tt.want) {
				t.Errorf("install = %+v, want %q", install, tt.want)
			}
			if *f.rebuilt != 1 {
				t.Errorf("rebuilt %d times", *f.rebuilt)
			}
			// Another try needs another preview, and can have it.
			if _, err := f.installer.Install(f.host, f.opts, pluginName); !errors.Is(err, ErrNotPreviewed) {
				t.Errorf("installing again = %v", err)
			}
			f.preview(pluginName)
		})
	}
}

func TestInstallNeedsACurrentPreview(t *testing.T) {
	tests := []struct {
		name   string
		before func(f *installFixture)
	}{
		{"none", func(*installFixture) {}},
		{"of another part", func(f *installFixture) { f.tool(rungName, noTool); f.preview(skillID) }},
		{"too old", func(f *installFixture) {
			f.preview(pluginName)
			f.installer.now = func() time.Time { return time.Now().Add(previewLife + time.Second) }
		}},
		{"other commands", func(f *installFixture) {
			f.preview(pluginName)
			f.file(".claude/plugins/known_marketplaces.json", `{"claude-plugins-official":{}}`)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newInstallFixture(t)
			f.tool(claudeProgram, addsPlugin)
			tt.before(&f)
			if _, err := f.installer.Install(f.host, f.opts, pluginName); !errors.Is(err, ErrNotPreviewed) {
				t.Errorf("error = %v", err)
			}
		})
	}
}

// A stop that comes once the part is in place does not undo that.
func TestStopOnceThePartIsInPlace(t *testing.T) {
	// Installs the plugin and then does not end.
	const lingers = `mkdir -p "$HOME/.claude/plugins"
[ "$2" = install ] || exit 0
echo '` + installedOK + `' > "$HOME/.claude/plugins/installed_plugins.json"
echo added
sleep 30`
	tests := []struct {
		name string
		stop func(f installFixture, stopHost context.CancelFunc)
	}{
		{"cancelled", func(f installFixture, _ context.CancelFunc) {
			if !f.installer.Cancel(pluginName) {
				f.t.Error("nothing to cancel")
			}
		}},
		{"the server stops", func(_ installFixture, stopHost context.CancelFunc) { stopHost() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newInstallFixture(t)
			f.tool(claudeProgram, lingers)
			waiting := f.host.Context
			ctx, stopHost := context.WithCancel(waiting)
			defer stopHost()
			f.host.Context = ctx
			f.preview(pluginName)
			f.start(pluginName)
			f.host.Context = waiting
			f.waitFor(pluginName, "added")
			tt.stop(f, stopHost)
			if install := f.end(pluginName); install.State != SetupSucceeded || install.Error != "" {
				t.Errorf("install = %+v", install)
			}
		})
	}
}

// What is run has to be what was previewed.
func TestInstallStopsWhenThePlaybookChanged(t *testing.T) {
	// Each run notes a real one, and puts $HOME/swap, if any, in its own place.
	const lists = `[ "$2" = --dry-run ] || echo ran >> "$HOME/ran"
cat "$HOME/list" || exit 1
[ ! -e "$HOME/swap" ] || mv "$HOME/swap" "$0"`
	tests := []struct {
		name   string
		change func(f installFixture, script string)
		want   string
	}{
		{"the script", func(f installFixture, script string) { f.write(script, `echo ran >> "$HOME/ran"`, 0o600) }, errPreviewOutdated.Error()},
		{"the script, during the dry run", func(f installFixture, _ string) { f.file("swap", `echo ran >> "$HOME/ran"`) }, errPreviewOutdated.Error()},
		{"what it would do", func(f installFixture, _ string) { f.file("list", "more\n") }, errPreviewOutdated.Error()},
		{"the dry run fails", func(f installFixture, _ string) { _ = os.Remove(filepath.Join(f.home, "list")) }, "exit status 1"},
		{"the script is gone", func(_ installFixture, script string) { _ = os.Remove(script) }, "no such file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newInstallFixture(t)
			f.python()
			f.file("list", "one\n")
			root := f.checkout(lists)
			f.opts.Playbooks = []string{root}
			f.preview(playbookID)
			// Changed once the install has begun, as by a pull before the lock.
			f.host.Hold = func(context.Context, string) (func(), error) {
				tt.change(f, filepath.Join(root, playbookDirName, playbookScript))
				return func() {}, nil
			}
			f.start(playbookID)
			if install := f.end(playbookID); install.State != SetupFailed || !strings.Contains(install.Error, tt.want) {
				t.Errorf("install = %+v, want %q", install, tt.want)
			}
			if _, err := os.Stat(filepath.Join(f.home, "ran")); !os.IsNotExist(err) {
				t.Errorf("the script was run: %v", err)
			}
		})
	}
}

func TestInstallFailsWhenTheCheckoutIsBusy(t *testing.T) {
	f := newInstallFixture(t)
	f.python()
	f.opts.Playbooks = []string{f.checkout(linksRules)}
	f.preview(playbookID)
	f.host.Hold = func(context.Context, string) (func(), error) { return nil, errors.New("already syncing") }
	f.start(playbookID)
	if install := f.end(playbookID); install.State != SetupFailed || !strings.Contains(install.Error, "already syncing") {
		t.Errorf("install = %+v", install)
	}
}

func TestPreviewWhoseDryRunFails(t *testing.T) {
	f := newInstallFixture(t)
	f.python()
	f.opts.Playbooks = []string{f.checkout(`echo "error: rung is not on PATH" >&2; exit 1`)}
	preview := f.preview(playbookID)
	if preview.Error != "python3: exit status 1" || !slices.Equal(preview.Output, []string{"error: rung is not on PATH"}) {
		t.Errorf("preview = %+v", preview)
	}
	if _, err := f.installer.Install(f.host, f.opts, playbookID); !errors.Is(err, ErrNotPreviewed) {
		t.Errorf("installing after a failed preview = %v", err)
	}
}

func TestPreviewThatTakesTooLong(t *testing.T) {
	f := newInstallFixture(t)
	f.python()
	f.installer.previewTimeout = 50 * time.Millisecond
	f.opts.Playbooks = []string{f.checkout("sleep 30")}
	if preview := f.preview(playbookID); !strings.Contains(preview.Error, "stopped after 50ms") {
		t.Errorf("preview = %+v", preview)
	}
}

func TestOneInstallAtATimeAndCancel(t *testing.T) {
	f := newInstallFixture(t)
	f.tool(claudeProgram, "echo started; sleep 30")
	f.tool(rungName, noTool)
	if f.installer.Cancel(pluginName) {
		t.Error("cancelled an install that never was")
	}
	f.preview(skillID)
	f.preview(pluginName)
	f.start(pluginName)
	f.waitFor(pluginName, "started")

	if _, err := f.installer.Install(f.host, f.opts, skillID); !errors.Is(err, ErrSetupBusy) {
		t.Errorf("second install = %v", err)
	}
	if _, err := f.installer.Preview(t.Context(), f.opts, skillID); !errors.Is(err, ErrSetupBusy) {
		t.Errorf("preview during an install = %v", err)
	}
	if f.installer.Cancel(skillID) || !f.installer.Cancel(pluginName) {
		t.Error("Cancel stopped the wrong install")
	}
	install := f.end(pluginName)
	if install.State != SetupStopped || install.Error != errInstallCancelled.Error() || *f.rebuilt != 1 {
		t.Errorf("install = %+v, rebuilt %d times", install, *f.rebuilt)
	}
	if f.installer.Cancel(pluginName) {
		t.Error("cancelled an install that had ended")
	}
}

// A cancel that is too late to stop the commands is not said to have worked.
func TestCancelOnceTheCommandsHaveEnded(t *testing.T) {
	f := newInstallFixture(t)
	f.tool(claudeProgram, addsPlugin)
	f.preview(pluginName)
	f.host.Rebuild = func(context.Context) {
		if f.installer.Cancel(pluginName) {
			t.Error("cancelled while the report was built")
		}
		if install, err := f.installer.Status(pluginName); err != nil || install.State != SetupRunning {
			t.Errorf("status while the report is built = %+v, %v", install, err)
		}
	}
	f.start(pluginName)
	if install := f.end(pluginName); install.State != SetupSucceeded {
		t.Errorf("install = %+v", install)
	}
}

func TestInstallWhenTheHostIsStopping(t *testing.T) {
	f := newInstallFixture(t)
	f.tool(claudeProgram, addsPlugin)
	f.preview(pluginName)
	f.host.Go = func(func()) bool { return false }
	if _, err := f.installer.Install(f.host, f.opts, pluginName); !errors.Is(err, ErrSetupStopping) {
		t.Errorf("error = %v", err)
	}
	if install := f.end(pluginName); install.State != SetupIdle {
		t.Errorf("install = %+v", install)
	}
}

func TestSetupInstallerUnknownPart(t *testing.T) {
	f := newInstallFixture(t)
	if _, err := f.installer.Status("nothing"); !errors.Is(err, ErrNoSetupPart) {
		t.Errorf("status = %v", err)
	}
	if _, err := f.installer.Preview(t.Context(), f.opts, "nothing"); !errors.Is(err, ErrNoSetupPart) {
		t.Errorf("preview = %v", err)
	}
	if _, err := f.installer.Install(f.host, f.opts, "nothing"); !errors.Is(err, ErrNoSetupPart) {
		t.Errorf("install = %v", err)
	}
}

func TestAppendLineKeepsTheEnd(t *testing.T) {
	var lines []string
	for range maxInstallLines {
		lines = appendLine(lines, "early")
	}
	if lines = appendLine(lines, "last"); len(lines) != maxInstallLines || lines[maxInstallLines-1] != "last" {
		t.Errorf("%d lines, the last %q", len(lines), lines[len(lines)-1])
	}
}

func TestAppendLineCutsALongLine(t *testing.T) {
	full := strings.Repeat("x", maxInstallLine)
	tests := []struct{ name, line, want string }{
		{"at the limit", full, full},
		{"over it", full + "rest", full + lineCutMark},
		{"in a rune", full[1:] + "é", full[1:] + lineCutMark},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := appendLine(nil, tt.line); got[0] != tt.want {
				t.Errorf("%d bytes, want %d", len(got[0]), len(tt.want))
			}
		})
	}
}
