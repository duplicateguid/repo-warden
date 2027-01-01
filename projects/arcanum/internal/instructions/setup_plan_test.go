package instructions

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	noTool      = "exit 1"
	installedOK = `{"plugins":{"claude-md-management@claude-plugins-official":[{"scope":"user","version":"1"}]}}`
)

// checkout makes a checkout of the playbook whose install script is a shell
// script, for a stand-in of Python to run, and returns its resolved path.
func (f setupFixture) checkout(script string) string {
	f.t.Helper()
	root := resolve(f.t.TempDir())
	f.write(filepath.Join(root, playbookDirName, playbookScript), script, 0o600)
	return root
}

// python stands in for Python: it runs the script, after -I, with a shell.
func (f setupFixture) python() { f.tool(pythonProgram, `shift; exec /bin/sh "$@"`) }

func (f setupFixture) plan(opts SetupOptions, id string) *setupPlan {
	f.t.Helper()
	part, err := opts.withSetupDefaults().installablePart(context.Background(), id)
	if err != nil {
		f.t.Fatal(err)
	}
	return part.plan
}

func TestIsPlaybookRemote(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://github.com/duplicateguid/agentic-dev.git", true},
		{"https://github.com/duplicateguid/agentic-dev", true},
		{"https://GitHub.com/DuplicateGuid/agentic-dev.git", true},
		{"git@github.com:duplicateguid/agentic-dev.git", true},
		{"ssh://git@github.com/duplicateguid/agentic-dev.git", true},
		{"", false},
		{"https://github.com/someone/agentic-dev.git", false},
		{"https://github.com/duplicateguid/agentic-dev-evil.git", false},
		{"https://github.com.evil.example/duplicateguid/agentic-dev.git", false},
		{"https://evil.example/github.com/duplicateguid/agentic-dev.git", false},
		{"https://evil.example/?github.com:duplicateguid/agentic-dev", false},
		{"https://github.com@evil.example/duplicateguid/agentic-dev", false},
		{"http://github.com/duplicateguid/agentic-dev", false},
		{"/home/dev/github.com/duplicateguid/agentic-dev", false},
		// U+0130 folds to an ASCII "i", and U+212A (the Kelvin sign) to "k".
		{"https://g\u0130thub.com/duplicateguid/agentic-dev.git", false},
		{"git@github.com:duplicateguid/agentic-dev.\u212Ait", false},
	}
	for _, tt := range tests {
		if got := IsPlaybookRemote(tt.url); got != tt.want {
			t.Errorf("IsPlaybookRemote(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestOnlySomePartsAreInstallable(t *testing.T) {
	f := newSetupFixture(t)
	f.python()
	f.tool(rungName, noTool)
	f.tool(claudeProgram, noTool)
	opts := f.options()
	opts.Playbooks = []string{f.checkout("")}
	want := map[string]bool{skillID: true, playbookID: true, pluginName: true}
	for _, row := range Setup(context.Background(), opts) {
		if row.Installable != want[row.ID] {
			t.Errorf("%s: installable = %v", row.ID, row.Installable)
		}
	}

	// Without the programs that install them, and without a checkout, none is.
	for _, row := range Setup(context.Background(), newSetupFixture(t).options()) {
		if row.Installable {
			t.Errorf("%s is installable on an empty machine", row.ID)
		}
	}
}

func TestPresentPartsAreNotInstallable(t *testing.T) {
	f := newSetupFixture(t)
	f.python()
	f.tool(rungName, noTool)
	f.tool(claudeProgram, noTool)
	f.file(".claude/skills/rung/SKILL.md", "x")
	f.file(".claude/plugins/installed_plugins.json", installedOK)
	for _, rule := range playbookRules {
		f.file(".claude/rules/"+rule, "x")
	}
	opts := f.options()
	opts.Playbooks = []string{f.checkout("")}
	for _, id := range []string{skillID, playbookID, pluginName} {
		if row := f.row(opts, id); row.State != SetupPresent || row.Installable {
			t.Errorf("row = %+v", row)
		}
	}
}

func TestSetupPlans(t *testing.T) {
	f := newSetupFixture(t)
	f.python()
	f.tool(rungName, noTool)
	f.tool(claudeProgram, noTool)
	f.file(".copilot/x", "x")
	opts := f.options()
	root := f.checkout("")
	opts.Playbooks = []string{root}
	bin := func(name string) string { return filepath.Join(f.bin, name) }

	install := []string{bin(claudeProgram), "plugin", "install", "claude-md-management@claude-plugins-official"}
	addMarketplace := []string{bin(claudeProgram), "plugin", "marketplace", "add", "anthropics/claude-plugins-official"}
	script := filepath.Join(root, "playbook", "install.py")
	runScript := []string{bin(pythonProgram), "-I", script, "--target=" + filepath.Join(f.home, ".claude")}

	check := func(id string, want ...[]string) *setupPlan {
		t.Helper()
		plan := f.plan(opts, id)
		if !slices.EqualFunc(plan.steps, want, slices.Equal[[]string]) || plan.dir != f.home {
			t.Errorf("%s: steps = %q in %s, want %q", id, plan.steps, plan.dir, want)
		}
		return plan
	}
	check(skillID, []string{bin(rungName), "skill", "install", "--target", "copilot"})
	check(pluginName, addMarketplace, install)
	if row := f.row(opts, pluginName); !strings.HasPrefix(row.Command, addMarket) {
		t.Errorf("command = %q, want the marketplace first", row.Command)
	}
	plan := check(playbookID, runScript)
	if !slices.Equal(plan.dryRun, append(slices.Clone(runScript), "--dry-run")) || plan.script != script || plan.checkout != root {
		t.Errorf("plan = %+v", plan)
	}

	f.file(".claude/plugins/known_marketplaces.json", `{"claude-plugins-official":{"source":{}}}`)
	check(pluginName, install)
	if row := f.row(opts, pluginName); row.Command != installPlugin {
		t.Errorf("command = %q", row.Command)
	}
}

func TestSkillPlanForBothTools(t *testing.T) {
	f := newSetupFixture(t)
	f.tool(rungName, noTool)
	f.file(".claude/x", "x")
	f.file(".copilot/x", "x")
	if steps := f.plan(f.options(), skillID).steps; len(steps) != 2 || steps[0][4] != "claude" || steps[1][4] != "copilot" {
		t.Errorf("steps = %q", steps)
	}
}

func TestPluginFileThatCannotBeReadIsNotInstalledOver(t *testing.T) {
	f := newSetupFixture(t)
	f.tool(claudeProgram, noTool)
	f.file(".claude/plugins/installed_plugins.json", "{")
	if row := f.row(f.options(), pluginName); row.Installable || row.State != SetupMissing {
		t.Errorf("row = %+v", row)
	}
}

func TestRelativePathsAreNotInstalledFrom(t *testing.T) {
	f := newSetupFixture(t)
	f.tool(rungName, noTool)
	t.Chdir(f.home)
	relative, err := filepath.Rel(f.home, f.bin)
	if err != nil {
		t.Fatal(err)
	}
	program, directory := f.options(), f.options()
	program.Path = relative
	directory.ClaudeDir = "config"
	for name, opts := range map[string]SetupOptions{"program": program, "directory": directory} {
		if row := f.row(opts, skillID); row.State != SetupMissing || row.Installable {
			t.Errorf("%s: row = %+v", name, row)
		}
	}
}

func TestTrackedPlaybook(t *testing.T) {
	f := newSetupFixture(t)
	first, second := f.checkout("1"), f.checkout("2")
	script := func(root string) string { return filepath.Join(root, playbookDirName, playbookScript) }

	linkedScript := resolve(t.TempDir())
	f.write(filepath.Join(linkedScript, playbookDirName, "x"), "", 0o600)
	linkedDir := resolve(t.TempDir())
	alias := filepath.Join(resolve(t.TempDir()), "alias")
	for link, target := range map[string]string{
		script(linkedScript):                      script(first),
		filepath.Join(linkedDir, playbookDirName): filepath.Join(first, playbookDirName),
		alias: second,
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name      string
		playbooks []string
		linked    string
		want      string
	}{
		{"none", nil, "", ""},
		{"the first", []string{first, second}, "", script(first)},
		{"the one linked to", []string{first, second}, script(second), script(second)},
		{"only another one is tracked", []string{first}, script(second), ""},
		{"tracked by a link to it", []string{alias}, "", script(second)},
		{"the script is a link", []string{linkedScript}, "", ""},
		{"its directory is a link", []string{linkedDir}, "", ""},
		{"gone", []string{filepath.Join(first, "gone")}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (SetupOptions{Playbooks: tt.playbooks}).trackedPlaybook(tt.linked); got != tt.want {
				t.Errorf("script = %q, want %q", got, tt.want)
			}
		})
	}
	if !HasPlaybookScript(first) || HasPlaybookScript(filepath.Join(first, "gone")) {
		t.Error("HasPlaybookScript is wrong")
	}
}

func TestInstallablePartRejects(t *testing.T) {
	f := newSetupFixture(t)
	for id, want := range map[string]error{
		"": ErrNoSetupPart, "../rung": ErrNoSetupPart, "rung skill install": ErrNoSetupPart,
		"claude": ErrNotInstallable, "pueue": ErrNotInstallable, playbookID: ErrNotInstallable,
	} {
		if _, err := f.options().withSetupDefaults().installablePart(t.Context(), id); !errors.Is(err, want) {
			t.Errorf("%q: error = %v, want %v", id, err, want)
		}
	}
}

func TestCommandLinesAreQuoted(t *testing.T) {
	plan := &setupPlan{steps: [][]string{{"/bin/a", "--x=1"}, {"/a dev's/b", "$(id)", ""}}}
	want := []string{"/bin/a --x=1", `'/a dev'\''s/b' '$(id)' ''`}
	if got := plan.commandLines(); !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestScriptDigest(t *testing.T) {
	f := newSetupFixture(t)
	large := f.file("large", strings.Repeat("x", maxScriptBytes+1))
	if _, err := (&setupPlan{script: large}).digest(); !errors.Is(err, errScriptTooLarge) {
		t.Errorf("error = %v", err)
	}
	if _, err := (&setupPlan{script: filepath.Join(f.home, "gone")}).digest(); err == nil {
		t.Error("a script that is gone has a digest")
	}
}
