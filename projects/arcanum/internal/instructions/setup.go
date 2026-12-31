package instructions

// Setup reports which of the tools that work on instruction files are in place,
// and for each missing one the command that installs it. It installs nothing.
//
// The commands are those of each project's own instructions:
// https://code.claude.com/docs/en/setup,
// https://docs.github.com/en/copilot/how-tos/set-up/install-copilot-cli,
// https://github.com/Nukesor/pueue#installation,
// https://github.com/duplicateguid/rung#install,
// https://github.com/duplicateguid/agentic-dev/tree/main/playbook and
// https://code.claude.com/docs/en/discover-plugins.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/parallel"
	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/shellenv"
)

// SetupState says whether a part of the setup is there.
type SetupState string

// The states of a setup row.
const (
	SetupPresent SetupState = "present"
	SetupMissing SetupState = "missing"
)

// SetupRow is one part of the setup.
type SetupRow struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	State SetupState `json:"state"`
	// Detail is the version found, or what is missing.
	Detail string `json:"detail"`
	// Command installs a missing part; empty for one that is present. The user
	// runs it: nothing here does.
	Command string `json:"command"`
}

// SetupOptions is everything Setup reads from.
type SetupOptions struct {
	// Options gives Home, ClaudeDir and CopilotDir; the rest is not used.
	Options
	// Path is the PATH the tools are looked for on.
	Path string
	// Env is the environment the tools are run with.
	Env []string
	// GOOS and GOARCH pick the rung release to download.
	GOOS, GOARCH string
	// Timeout bounds each run of a tool; zero means setupTimeout.
	Timeout time.Duration
}

const (
	setupTimeout = 5 * time.Second
	// maxPluginsBytes is the largest installed plugins file that is read.
	maxPluginsBytes = 4 << 20

	rungName          = "rung"
	skillsDirName     = "skills"
	skillFileName     = "SKILL.md"
	pluginsDirName    = "plugins"
	installedFileName = "installed_plugins.json"
	pluginName        = "claude-md-management"
	pluginMarket      = "claude-plugins-official"
	playbookDirName   = "playbook"
	playbookScript    = "install.py"

	detailNotFound     = "not found"
	detailNotInstalled = "not installed"
	detailInstalled    = "installed"
	detailNoVersion    = "no version reported"
	detailUnreadable   = "installed plugins file cannot be read"

	installClaude  = "curl -fsSL https://claude.ai/install.sh | bash"
	installCopilot = "curl -fsSL https://gh.io/copilot-install | bash"
	installPueue   = "cargo install --locked pueue"
	installRungGo  = "go install udit.ca/rung@latest"
	installRung    = "mkdir -p ~/.local/bin && gh release download --repo duplicateguid/rung --pattern %s" +
		" --output ~/.local/bin/rung --clobber && chmod +x ~/.local/bin/rung"
	installSkill    = "rung skill install --target %s"
	clonePlaybook   = "git clone https://github.com/duplicateguid/agentic-dev.git ~/agentic-dev && python3 ~/agentic-dev/playbook/install.py"
	installPlugin   = "claude plugin install " + pluginName + "@" + pluginMarket
	runPlaybook     = "python3 %s"
	playbookTarget  = " --target %s"
	rulesPresentFmt = "%d rules"
	rulesPartialFmt = "%d of %d rules"
)

// playbookRules are the rules the playbook installs without an optional pack.
var playbookRules = []string{
	"async-execution.md", "code-quality.md", "planning.md",
	"pr-hygiene-and-git-safety.md", "todo-discipline.md",
}

// quietEnv keeps a version check from updating the tool or rewriting its files.
var quietEnv = []string{
	"RUNG_NO_UPDATE_CHECK=1", "RUNG_NO_SKILL_REFRESH=1",
	"COPILOT_AUTO_UPDATE=false", "DISABLE_AUTOUPDATER=1",
}

var versionPattern = regexp.MustCompile(`\d+(\.\d+)+`)

// DefaultSetupOptions returns the options for this user: the directories of
// DefaultOptions, and the PATH that commands of the service are run with.
func DefaultSetupOptions() (SetupOptions, error) {
	opts, err := DefaultOptions()
	if err != nil {
		return SetupOptions{}, err
	}
	path := shellenv.ExpandedPath()
	return SetupOptions{
		Options: opts, Path: path, Env: shellenv.CommandEnv(path),
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
	}, nil
}

// Setup looks for each part of the setup, the tools at the same time.
func Setup(ctx context.Context, opts SetupOptions) []SetupRow {
	opts.Options = opts.withDefaults()
	if opts.Timeout == 0 {
		opts.Timeout = setupTimeout
	}
	checks := []func() SetupRow{
		func() SetupRow { return opts.toolRow(ctx, "claude", "Claude Code", installClaude) },
		func() SetupRow { return opts.toolRow(ctx, "copilot", "Copilot CLI", installCopilot) },
		func() SetupRow { return opts.toolRow(ctx, rungName, rungName, opts.rungCommand()) },
		opts.skillRow,
		opts.playbookRow,
		func() SetupRow { return opts.toolRow(ctx, "pueue", "pueue", installPueue) },
		opts.pluginRow,
	}
	return parallel.Map(checks, func(_ int, check func() SetupRow) SetupRow { return check() })
}

func presentRow(id, name, detail string) SetupRow {
	return SetupRow{ID: id, Name: name, State: SetupPresent, Detail: detail}
}

func missingRow(id, name, detail, command string) SetupRow {
	return SetupRow{ID: id, Name: name, State: SetupMissing, Detail: detail, Command: command}
}

// toolRow is the row of a program, which is present when it is on the PATH. The
// program is named as the row's id.
func (o SetupOptions) toolRow(ctx context.Context, id, name, command string) SetupRow {
	path, err := shellenv.LookPath(id, o.Path)
	if err != nil {
		return missingRow(id, name, detailNotFound, command)
	}
	return presentRow(id, name, o.version(ctx, path))
}

// version is what "path --version" reports, or says that it reported nothing.
func (o SetupOptions) version(ctx context.Context, path string) string {
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	cmd := boundedexec.Command(ctx, path, "--version").KillGroup()
	cmd.Env = append(append([]string{}, o.Env...), quietEnv...)
	out, err := cmd.Output()
	if version := versionPattern.FindString(string(out)); err == nil && version != "" {
		return version
	}
	return detailNoVersion
}

func (o SetupOptions) rungCommand() string {
	assets := map[string]string{
		platform.Linux + "/amd64":  rungName,
		platform.Darwin + "/amd64": "rung-darwin-amd64",
		platform.Darwin + "/arm64": "rung-darwin-arm64",
	}
	asset, ok := assets[o.GOOS+"/"+o.GOARCH]
	if !ok {
		return installRungGo
	}
	return fmt.Sprintf(installRung, asset)
}

// skillRow looks for the rung skill in each tool that has a user directory, and
// in Claude's when neither has one.
func (o SetupOptions) skillRow() SetupRow {
	const id, name = "rung-skill", "rung skill"
	dirs := []struct {
		tool  Tool
		label string
		dir   string
	}{{ToolClaude, "Claude", o.ClaudeDir}, {ToolCopilot, "Copilot", o.CopilotDir}}
	var without, commands []string
	used := 0
	for _, d := range dirs {
		if !isDir(d.dir) {
			continue
		}
		used++
		if !isFile(filepath.Join(d.dir, skillsDirName, rungName, skillFileName)) {
			without = append(without, d.label)
			commands = append(commands, fmt.Sprintf(installSkill, d.tool))
		}
	}
	if used == 0 {
		without, commands = []string{dirs[0].label}, []string{fmt.Sprintf(installSkill, ToolClaude)}
	}
	if len(without) == 0 {
		return presentRow(id, name, detailInstalled)
	}
	return missingRow(id, name, detailNotInstalled+" for "+strings.Join(without, " and "), strings.Join(commands, " && "))
}

// playbookRow looks for the playbook's rules in Claude's user directory.
func (o SetupOptions) playbookRow() SetupRow {
	const id, name = "playbook", "agentic-dev playbook"
	found, checkout := 0, ""
	for _, rule := range playbookRules {
		path := filepath.Join(o.ClaudeDir, rulesDirName, rule)
		if !isFile(path) {
			continue
		}
		found++
		if checkout == "" {
			checkout = playbookCheckout(path, rule)
		}
	}
	switch found {
	case len(playbookRules):
		return presentRow(id, name, fmt.Sprintf(rulesPresentFmt, found))
	case 0:
		return missingRow(id, name, detailNotInstalled, o.playbookCommand(""))
	}
	return missingRow(id, name, fmt.Sprintf(rulesPartialFmt, found, len(playbookRules)), o.playbookCommand(checkout))
}

// playbookCheckout is the install script of the checkout the rule at path links
// into, or empty when it is no such link.
func playbookCheckout(path, rule string) string {
	root, ok := strings.CutSuffix(resolve(path), filepath.Join(string(filepath.Separator)+playbookDirName, rulesDirName, rule))
	if !ok {
		return ""
	}
	script := filepath.Join(root, playbookDirName, playbookScript)
	if !isFile(script) {
		return ""
	}
	return script
}

// playbookCommand runs the install script, cloning the playbook first when
// there is no checkout of it.
func (o SetupOptions) playbookCommand(script string) string {
	command := clonePlaybook
	if script != "" {
		command = fmt.Sprintf(runPlaybook, shellQuote(script))
	}
	if o.ClaudeDir != filepath.Join(o.Home, claudeDirName) {
		command += fmt.Sprintf(playbookTarget, shellQuote(o.ClaudeDir))
	}
	return command
}

// shellQuote makes s one word of a POSIX shell command.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// installedPlugins is the part of Claude's installed_plugins.json that is read:
// the installations of each "plugin@marketplace".
type installedPlugins struct {
	Plugins map[string][]struct {
		Scope   string `json:"scope"`
		Version string `json:"version"`
	} `json:"plugins"`
}

func (o SetupOptions) pluginRow() SetupRow {
	missing := func(detail string) SetupRow { return missingRow(pluginName, pluginName, detail, installPlugin) }
	installed, err := readPlugins(filepath.Join(o.ClaudeDir, pluginsDirName, installedFileName))
	switch {
	case os.IsNotExist(err):
		return missing(detailNotInstalled)
	case err != nil:
		return missing(detailUnreadable)
	}
	for key, entries := range installed.Plugins {
		if name, _, _ := strings.Cut(key, "@"); name != pluginName || len(entries) == 0 {
			continue
		}
		detail := strings.TrimSpace(entries[0].Version + " " + entries[0].Scope + " scope")
		return presentRow(pluginName, pluginName, detail)
	}
	return missing(detailNotInstalled)
}

func readPlugins(path string) (installedPlugins, error) {
	var installed installedPlugins
	// Looked at first, since openRegular does not say that a file is not there.
	if _, err := os.Stat(path); err != nil {
		return installed, err
	}
	file, _, err := openRegular(path)
	if err != nil {
		return installed, err
	}
	defer func() { _ = file.Close() }()
	err = json.NewDecoder(io.LimitReader(file, maxPluginsBytes)).Decode(&installed)
	return installed, err
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// openRegular opens path if it is a regular file. It does not block on a FIFO.
func openRegular(path string) (*os.File, os.FileInfo, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, nil, ErrNotReadable
	}
	return file, info, nil
}
