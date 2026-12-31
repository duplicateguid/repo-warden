package instructions

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/shellenv"
)

// setupFixture is a home and a PATH of their own, with stand-ins for the tools.
type setupFixture struct {
	t         *testing.T
	home, bin string
}

func newSetupFixture(t *testing.T) setupFixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-ins are shell scripts")
	}
	return setupFixture{t: t, home: t.TempDir(), bin: t.TempDir()}
}

func (f setupFixture) options() SetupOptions {
	return SetupOptions{
		Options: Options{Home: f.home}, Path: f.bin, Env: []string{"PATH=/usr/bin:/bin"},
		GOOS: "linux", GOARCH: "amd64",
	}
}

func (f setupFixture) write(path, content string, mode os.FileMode) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		f.t.Fatal(err)
	}
}

func (f setupFixture) file(rel, content string) string {
	path := filepath.Join(f.home, filepath.FromSlash(rel))
	f.write(path, content, 0o600)
	return path
}

func (f setupFixture) tool(name, script string) {
	f.write(filepath.Join(f.bin, name), "#!/bin/sh\n"+script+"\n", 0o700)
}

func (f setupFixture) row(opts SetupOptions, id string) SetupRow {
	f.t.Helper()
	for _, row := range Setup(context.Background(), opts) {
		if row.ID == id {
			return row
		}
	}
	f.t.Fatalf("no row %q", id)
	return SetupRow{}
}

func TestSetupOnAnEmptyMachine(t *testing.T) {
	f := newSetupFixture(t)
	rows := Setup(context.Background(), f.options())
	ids := []string{"claude", "copilot", "rung", "rung-skill", "playbook", "pueue", "claude-md-management"}
	if len(rows) != len(ids) {
		t.Fatalf("rows = %v", rows)
	}
	for i, row := range rows {
		if row.ID != ids[i] || row.State != SetupMissing || row.Command == "" || row.Detail == "" || row.Name == "" {
			t.Errorf("row %d = %+v, want a missing %s with a command", i, row, ids[i])
		}
	}
}

func TestSetupToolVersions(t *testing.T) {
	tests := []struct{ name, script, want string }{
		{"version", `echo "rung 0.5.11 (commit: abc)"`, "0.5.11"},
		{"quiet about updates", `echo "$RUNG_NO_UPDATE_CHECK.$RUNG_NO_SKILL_REFRESH"`, "1.1"},
		{"fails", `echo 1.2; exit 1`, detailNoVersion},
		{"no number", `echo hello`, detailNoVersion},
		{"hangs", `sleep 30`, detailNoVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newSetupFixture(t)
			f.tool("rung", tt.script)
			opts := f.options()
			if tt.name == "hangs" {
				opts.Timeout = 50 * time.Millisecond
			}
			row := f.row(opts, "rung")
			if row.State != SetupPresent || row.Detail != tt.want || row.Command != "" {
				t.Errorf("row = %+v, want present %q", row, tt.want)
			}
		})
	}
}

func TestSetupRungCommand(t *testing.T) {
	tests := []struct{ goos, goarch, want string }{
		{"linux", "amd64", "--pattern rung --output"},
		{"darwin", "arm64", "--pattern rung-darwin-arm64 "},
		{"darwin", "amd64", "--pattern rung-darwin-amd64 "},
		{"linux", "arm64", installRungGo},
	}
	for _, tt := range tests {
		got := SetupOptions{GOOS: tt.goos, GOARCH: tt.goarch}.rungCommand()
		if !strings.Contains(got, tt.want) {
			t.Errorf("%s/%s: %q lacks %q", tt.goos, tt.goarch, got, tt.want)
		}
	}
}

func TestSetupSkill(t *testing.T) {
	const skill = "skills/rung/SKILL.md"
	tests := []struct {
		name            string
		files           []string
		state           SetupState
		detail, command string
	}{
		{"neither tool", nil, SetupMissing, "not installed for Claude", "rung skill install --target claude"},
		{"claude has it", []string{".claude/" + skill}, SetupPresent, detailInstalled, ""},
		{"copilot lacks it", []string{".claude/" + skill, ".copilot/config.json"}, SetupMissing,
			"not installed for Copilot", "rung skill install --target copilot"},
		{"both lack it", []string{".claude/x", ".copilot/x"}, SetupMissing, "not installed for Claude and Copilot",
			"rung skill install --target claude && rung skill install --target copilot"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newSetupFixture(t)
			for _, file := range tt.files {
				f.file(file, "x")
			}
			row := f.row(f.options(), "rung-skill")
			if row.State != tt.state || row.Detail != tt.detail || row.Command != tt.command {
				t.Errorf("row = %+v", row)
			}
		})
	}
}

func TestSetupPlaybook(t *testing.T) {
	f := newSetupFixture(t)
	if row := f.row(f.options(), "playbook"); row.Command != clonePlaybook {
		t.Errorf("row = %+v, want the clone", row)
	}

	f.file(".claude/rules/planning.md", "x")
	if row := f.row(f.options(), "playbook"); row.Detail != "1 of 5 rules" || row.Command != clonePlaybook {
		t.Errorf("row = %+v, want one copied rule", row)
	}

	checkout := filepath.Join(resolve(t.TempDir()), "a dev's")
	f.write(filepath.Join(checkout, "playbook", "rules", "code-quality.md"), "x", 0o600)
	f.write(filepath.Join(checkout, "playbook", "install.py"), "x", 0o600)
	link := filepath.Join(f.home, ".claude", "rules", "code-quality.md")
	if err := os.Symlink(filepath.Join(checkout, "playbook", "rules", "code-quality.md"), link); err != nil {
		t.Fatal(err)
	}
	want := "python3 " + shellQuote(filepath.Join(checkout, "playbook", "install.py"))
	if row := f.row(f.options(), "playbook"); row.Command != want || !strings.Contains(want, `'\''`) {
		t.Errorf("command = %q, want %q", row.Command, want)
	}

	for _, rule := range playbookRules {
		if rule != "code-quality.md" {
			f.file(".claude/rules/"+rule, "x")
		}
	}
	if row := f.row(f.options(), "playbook"); row.State != SetupPresent || row.Detail != "5 rules" {
		t.Errorf("row = %+v, want present", row)
	}
}

func TestSetupPlaybookTarget(t *testing.T) {
	f := newSetupFixture(t)
	opts := f.options()
	opts.ClaudeDir = filepath.Join(f.home, "elsewhere")
	want := clonePlaybook + " --target " + shellQuote(opts.ClaudeDir)
	if row := f.row(opts, "playbook"); row.Command != want {
		t.Errorf("command = %q, want %q", row.Command, want)
	}
}

func TestSetupPlugin(t *testing.T) {
	tests := []struct {
		name, content, detail string
		state                 SetupState
	}{
		{"installed", `{"version":2,"plugins":{"claude-md-management@claude-plugins-official":[{"scope":"user","version":"1.0.0"}]}}`,
			"1.0.0 user scope", SetupPresent},
		{"another plugin", `{"version":2,"plugins":{"brag@brag":[{"scope":"user"}]}}`, detailNotInstalled, SetupMissing},
		{"no installation left", `{"plugins":{"claude-md-management@x":[]}}`, detailNotInstalled, SetupMissing},
		{"not JSON", `{`, detailUnreadable, SetupMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newSetupFixture(t)
			f.file(".claude/plugins/installed_plugins.json", tt.content)
			row := f.row(f.options(), pluginName)
			if row.State != tt.state || row.Detail != tt.detail {
				t.Errorf("row = %+v", row)
			}
		})
	}
}

func TestSetupPluginFileIsADirectory(t *testing.T) {
	f := newSetupFixture(t)
	f.file(".claude/plugins/installed_plugins.json/x", "x")
	if row := f.row(f.options(), pluginName); row.Detail != detailUnreadable {
		t.Errorf("row = %+v", row)
	}
}

func TestDefaultSetupOptions(t *testing.T) {
	opts, err := DefaultSetupOptions()
	if err != nil {
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if opts.Home != home || opts.Path != shellenv.ExpandedPath() || opts.GOOS != runtime.GOOS || len(opts.Env) == 0 {
		t.Errorf("options = %+v", opts.Options)
	}
}
