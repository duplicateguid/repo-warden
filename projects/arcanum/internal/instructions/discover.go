package instructions

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	claudeDirName  = ".claude"
	copilotDirName = ".copilot"

	claudeFileName  = "CLAUDE.md"
	localFileName   = "CLAUDE.local.md"
	agentsFileName  = "AGENTS.md"
	copilotFileName = "copilot-instructions.md"

	rulesDirName        = "rules"
	instructionsDirName = "instructions"
	githubDirName       = ".github"

	markdownSuffix     = ".md"
	instructionsSuffix = ".instructions.md"

	claudeConfigDirEnv = "CLAUDE_CONFIG_DIR"
	copilotHomeEnv     = "COPILOT_HOME"

	idLength      = 32
	bytesPerToken = 4
)

// RepoInput is one repository to look in.
type RepoInput struct {
	ID   string
	Path string
}

// Options is everything Discover reads from; it takes no path from elsewhere.
type Options struct {
	// Home is the user's home directory.
	Home string
	// ClaudeDir and CopilotDir are the tools' user directories; empty means
	// .claude and .copilot under Home.
	ClaudeDir  string
	CopilotDir string
	Repos      []RepoInput
	// AgentTool is the tool of the agent that Arcanum is set to use; empty
	// means ToolClaude.
	AgentTool Tool
	// Now is the time of the check; nil means time.Now.
	Now func() time.Time
	// WeightBudgetTokens is the budget of the Weight rule; zero means
	// DefaultWeightBudgetTokens.
	WeightBudgetTokens int
}

// DefaultOptions returns the options for this user, honouring
// CLAUDE_CONFIG_DIR and COPILOT_HOME. The caller sets Repos.
func DefaultOptions() (Options, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Options{}, err
	}
	return Options{
		Home:       home,
		ClaudeDir:  os.Getenv(claudeConfigDirEnv),
		CopilotDir: os.Getenv(copilotHomeEnv),
	}, nil
}

func (o Options) withDefaults() Options {
	o.ClaudeDir = cmp.Or(o.ClaudeDir, filepath.Join(o.Home, claudeDirName))
	o.CopilotDir = cmp.Or(o.CopilotDir, filepath.Join(o.Home, copilotDirName))
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

// Discover lists the homes, files and repositories. Findings are left empty.
// It stops walking directories and looking in further repositories once ctx is
// done, and the report is then incomplete.
//
// The work done for each tool's user files, and for each repository, has a
// budget (see meter), so that no repository can make the report slow or large.
// Where it runs out, the files found until then are listed and the rest are not.
func Discover(ctx context.Context, opts Options) Report {
	return newCollector(ctx, opts.withDefaults()).discover()
}

func (c *collector) discover() Report {
	report := Report{
		CheckedAt:          c.opts.Now(),
		WeightBudgetTokens: cmp.Or(c.opts.WeightBudgetTokens, DefaultWeightBudgetTokens),
		Homes:              c.homes(),
		Repos:              []Repo{},
		Findings:           []Finding{},
	}
	report.ActiveTool = activeTool(c.opts.AgentTool, report.Homes)
	user := c.discoverUser()
	report.UserPartial = c.userPartial
	for _, input := range c.opts.Repos {
		if c.ctx.Err() != nil {
			// Not reached in time: listed, as one that was not looked through.
			report.Repos = append(report.Repos, unreached(input))
			continue
		}
		report.Repos = append(report.Repos, c.discoverRepo(input, user))
	}
	report.Files = c.listFiles()
	report.scopeViews = c.reached
	report.AlwaysLoadedTokens = alwaysLoadedTokens(report.Files)
	return report
}

// unreached is a repository that the report's time ended before.
func unreached(input RepoInput) Repo {
	return Repo{
		RepoID:  input.ID,
		FileIDs: []string{},
		Tokens:  map[Tool]int{ToolClaude: 0, ToolCopilot: 0},
		Partial: true,
		path:    input.Path,
	}
}

// Build lists the files and runs every rule on them: Discover, then Check,
// with the findings in the report and what was cut short marked partial. Once
// ctx is done it returns what it has, with every repository and the user's files
// marked, since not every rule has seen them.
func Build(ctx context.Context, opts Options) Report {
	report := Discover(ctx, opts)
	found, unchecked := Check(ctx, report)
	report.Findings = found
	late := ctx.Err() != nil
	report.UserPartial = report.UserPartial || late || slices.Contains(unchecked, "")
	for i, repo := range report.Repos {
		report.Repos[i].Partial = repo.Partial || late || slices.Contains(unchecked, repo.RepoID)
	}
	return report
}

// AnyToolHome reports whether the user directory of Claude Code or Copilot
// exists, as Report.Homes would say, without looking at anything else.
func AnyToolHome(opts Options) bool {
	opts = opts.withDefaults()
	return isDir(opts.ClaudeDir) || isDir(opts.CopilotDir)
}

// ActiveTool is the tool that Report.ActiveTool would name, without looking at
// anything but the two user directories.
func ActiveTool(opts Options) Tool {
	c := &collector{opts: opts.withDefaults()}
	return activeTool(c.opts.AgentTool, c.homes())
}

func (c *collector) homes() map[Tool]ToolHome {
	return map[Tool]ToolHome{
		ToolClaude:  c.home(c.opts.ClaudeDir),
		ToolCopilot: c.home(c.opts.CopilotDir),
	}
}

func (c *collector) home(dir string) ToolHome {
	return ToolHome{Found: newWalker(nil).walk(dir).dir, Dir: c.display(dir)}
}

// display shortens a path under the home directory to start with "~".
func (c *collector) display(path string) string {
	rel, ok := within(c.opts.Home, path)
	if !ok {
		return path
	}
	if rel == "." {
		return "~"
	}
	return "~/" + filepath.ToSlash(rel)
}

// within returns path relative to root, if it is root or below it.
func within(root, path string) (string, bool) {
	if root == "" || path == "" {
		return "", false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return rel, true
}

func fileID(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:])[:idLength]
}
