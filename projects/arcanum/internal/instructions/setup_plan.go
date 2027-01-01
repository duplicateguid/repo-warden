package instructions

// How the parts of the setup that Arcanum can install itself are installed. A
// plan is made of fixed words, the paths of programs on the PATH, the user's
// directories and the path of a tracked checkout. Nothing of it comes from a
// request, and nothing is read back from the command that a row shows.

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"udit.ca/arcanum/internal/shellenv"
)

const (
	flagTarget = "--target"
	flagDryRun = "--dry-run"
	// flagIsolated has Python take no modules from the script's directory or
	// from the environment.
	flagIsolated = "-I"
	verbInstall  = "install"

	// maxScriptBytes is the largest install script that is run.
	maxScriptBytes = 1 << 20
)

var (
	// ErrNoSetupPart says that no part of the setup has the id.
	ErrNoSetupPart = errors.New("no such part of the setup")
	// ErrNotInstallable says that Arcanum does not install the part, or that it
	// is there already, and runs if it is one that has to.
	ErrNotInstallable = errors.New("Arcanum cannot install this: it is installed already, or its command is for you to run")

	errScriptTooLarge = errors.New("the install script is too large")
)

// playbookRemotes are the URLs of the playbook's repository, in lower case and
// without ".git".
var playbookRemotes = []string{
	"https://github.com/duplicateguid/agentic-dev",
	"git@github.com:duplicateguid/agentic-dev",
	"ssh://git@github.com/duplicateguid/agentic-dev",
}

// IsPlaybookRemote reports whether url is that of the playbook's repository. It
// compares the whole of it, so that no other host or path can look like it.
// A URL that is not all ASCII is refused, since folding its case can make it so:
// strings.ToLower turns U+0130 into "i".
func IsPlaybookRemote(url string) bool {
	if strings.ContainsFunc(url, func(r rune) bool { return r > unicode.MaxASCII }) {
		return false
	}
	return slices.Contains(playbookRemotes, strings.TrimSuffix(strings.ToLower(url), ".git"))
}

// setupPlan is what installs a part.
type setupPlan struct {
	// start, if it is set, starts a part that is installed, in place of steps.
	start func(ctx context.Context) error
	// steps are run in order, each a program and its arguments.
	steps [][]string
	// dryRun prints what the steps would change, and changes nothing. Nil when
	// there is no such command.
	dryRun []string
	// checkout is the repository that script, which the steps run, belongs to.
	// Both are empty when the steps run no file of a repository.
	checkout, script string
	dir              string
	env              []string
}

// newPlan is a plan that runs in the home directory, so that no repository's
// settings apply. It is nil when a path is relative, since that would then lead
// elsewhere than where the setup was looked for.
func (o SetupOptions) newPlan(paths ...string) *setupPlan {
	for _, path := range append(paths, o.Home, o.ClaudeDir, o.CopilotDir) {
		if !filepath.IsAbs(path) {
			return nil
		}
	}
	env := append(append([]string{}, o.Env...), quietEnv...)
	return &setupPlan{dir: o.Home, env: append(env, "NO_COLOR=1")}
}

// planWith is newPlan for steps that run a program, nil when that is missing.
func (o SetupOptions) planWith(program string) (plan *setupPlan, path string) {
	path, err := shellenv.LookPath(program, o.Path)
	if err != nil {
		return nil, ""
	}
	return o.newPlan(path), path
}

// skillPlan has rung install its skill for each of the tools.
func (o SetupOptions) skillPlan(tools []Tool) *setupPlan {
	plan, rung := o.planWith(rungName)
	if plan == nil {
		return nil
	}
	for _, tool := range tools {
		plan.steps = append(plan.steps, []string{rung, "skill", verbInstall, flagTarget, string(tool)})
	}
	return plan
}

// pluginPlan has Claude Code install the plugin, after adding its marketplace
// when that is not known.
func (o SetupOptions) pluginPlan(marketKnown bool) *setupPlan {
	plan, claude := o.planWith(claudeProgram)
	if plan == nil {
		return nil
	}
	if !marketKnown {
		plan.steps = append(plan.steps, []string{claude, "plugin", "marketplace", "add", pluginMarketRepo})
	}
	plan.steps = append(plan.steps, []string{claude, "plugin", verbInstall, pluginSpec})
	return plan
}

// playbookPlan runs the script of a tracked checkout.
func (o SetupOptions) playbookPlan(script string) *setupPlan {
	plan, python := o.planWith(pythonProgram)
	if plan == nil {
		return nil
	}
	step := []string{python, flagIsolated, script, flagTarget + "=" + o.ClaudeDir}
	plan.steps = [][]string{step}
	plan.dryRun = append(slices.Clone(step), flagDryRun)
	plan.script, plan.checkout = script, filepath.Dir(filepath.Dir(script))
	return plan
}

// trackedPlaybook is the install script of a tracked checkout: the one at
// linked, or of any when linked is empty. It is empty when there is none. A
// script that is, or is reached by, a link inside the checkout is not taken: it
// could be a file of another repository.
func (o SetupOptions) trackedPlaybook(linked string) string {
	for _, checkout := range o.Playbooks {
		script := filepath.Join(resolve(checkout), playbookDirName, playbookScript)
		if (linked == "" || script == linked) && filepath.IsAbs(script) && resolve(script) == script && isFile(script) {
			return script
		}
	}
	return ""
}

// HasPlaybookScript reports whether the repository at path has a file where the
// playbook has its install script. It says nothing of whose repository it is.
func HasPlaybookScript(path string) bool {
	return isFile(filepath.Join(path, playbookDirName, playbookScript))
}

// installablePart looks for the part with the id, and fails unless it is one
// that Arcanum can install, or start, and that needs it.
func (o SetupOptions) installablePart(ctx context.Context, id string) (setupPart, error) {
	i := slices.IndexFunc(setupChecks, func(check setupCheck) bool { return check.id == id })
	if i < 0 {
		return setupPart{}, ErrNoSetupPart
	}
	part := setupChecks[i].look(ctx, o)
	if part.plan == nil {
		return part, ErrNotInstallable
	}
	return part, nil
}

// sameAs reports whether both plans run the same commands.
func (p *setupPlan) sameAs(other *setupPlan) bool {
	return slices.EqualFunc(p.steps, other.steps, slices.Equal[[]string]) && slices.Equal(p.dryRun, other.dryRun)
}

// digest is that of the script, zero when there is none.
func (p *setupPlan) digest() (sum [sha256.Size]byte, err error) {
	if p.script == "" {
		return sum, nil
	}
	file, info, err := openRegular(p.script)
	if err != nil {
		return sum, err
	}
	defer func() { _ = file.Close() }()
	if info.Size() > maxScriptBytes {
		return sum, errScriptTooLarge
	}
	content, err := io.ReadAll(io.LimitReader(file, maxScriptBytes))
	if err != nil {
		return sum, err
	}
	return sha256.Sum256(content), nil
}

// plainWord is an argument that a shell takes as it is.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// commandLines are the steps as the user would type them, to be read only.
func (p *setupPlan) commandLines() []string {
	lines := make([]string, len(p.steps))
	for i, step := range p.steps {
		words := make([]string, len(step))
		for j, word := range step {
			words[j] = word
			if !plainWord.MatchString(word) {
				words[j] = shellQuote(word)
			}
		}
		lines[i] = strings.Join(words, " ")
	}
	return lines
}
