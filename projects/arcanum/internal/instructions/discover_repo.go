package instructions

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	gitName = ".git"
	// maxRepoDirs bounds the walk of one repository.
	maxRepoDirs = 20000
)

// skippedDirs hold code that is not the repository's, or build output. Hidden
// directories are skipped too.
var skippedDirs = map[string]bool{
	"node_modules": true, "vendor": true, "worktrees": true, "target": true,
	"dist": true, "build": true, "venv": true, "__pycache__": true,
}

var (
	taskfiles = []string{
		"Taskfile.yml", "Taskfile.yaml", "Taskfile.dist.yml", "Taskfile.dist.yaml",
		"Makefile", "makefile", "GNUmakefile", ".gitlab-ci.yml",
	}
	workflowPatterns = []string{"*.yml", "*.yaml"}
)

// repoWalk is the state of looking through one repository.
type repoWalk struct {
	c *collector
	s *scope
	// hasMemory reports a CLAUDE.md file at the root or above it, which stops
	// Claude Code reading AGENTS.md files by default.
	hasMemory bool
	dirs      int
}

func (c *collector) discoverRepo(input RepoInput, user *scope) Repo {
	s := newScope(input.Path, input.ID)
	w := &repoWalk{c: c, s: s, hasMemory: c.memoryAtOrAbove(input.Path)}
	w.walk(input.Path, "")
	c.shareLinked(s)
	repo := Repo{
		RepoID:      input.ID,
		FileIDs:     []string{},
		Sessions30d: c.sessions30d(input.Path),
		Tokens:      c.startTokens(user, s),
		path:        input.Path,
		automation:  hasAutomation(input.Path),
	}
	for id := range s.own {
		repo.FileIDs = append(repo.FileIDs, id)
	}
	slices.SortFunc(repo.FileIDs, func(a, b string) int {
		return strings.Compare(c.files[a].path, c.files[b].path)
	})
	return repo
}

// claudeMemory are the files that count as a directory having its own CLAUDE.md.
func claudeMemory(dir string) []string {
	return []string{
		filepath.Join(dir, claudeFileName),
		filepath.Join(dir, claudeDirName, claudeFileName),
		filepath.Join(dir, localFileName),
	}
}

func (c *collector) hasMemory(dir string) bool {
	userFile := filepath.Join(c.opts.ClaudeDir, claudeFileName)
	return slices.ContainsFunc(claudeMemory(dir), func(p string) bool {
		return p != userFile && present(p)
	})
}

// memoryAtOrAbove looks at root and its ancestors up to the home directory.
func (c *collector) memoryAtOrAbove(root string) bool {
	if c.hasMemory(root) {
		return true
	}
	if _, ok := within(c.opts.Home, root); !ok {
		return false
	}
	for dir := root; dir != filepath.Clean(c.opts.Home); {
		dir = filepath.Dir(dir)
		if c.hasMemory(dir) {
			return true
		}
	}
	return false
}

// walk visits dir, whose path relative to the root is rel, and those below it,
// leaving out other repositories and linked worktrees. It stops once the
// collector's context is done.
func (w *repoWalk) walk(dir, rel string) {
	w.dirs++
	if w.dirs > maxRepoDirs || w.c.ctx.Err() != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	w.visit(dir, rel)
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") || skippedDirs[name] {
			continue
		}
		sub := filepath.Join(dir, name)
		if _, err := os.Lstat(filepath.Join(sub, gitName)); err == nil {
			continue
		}
		w.walk(sub, path.Join(rel, name))
	}
}

// visit records the files of one directory. Claude's come first, so that what
// they import is known before AGENTS.md is placed.
func (w *repoWalk) visit(dir, rel string) {
	w.addClaude(dir, rel)
	w.addAgents(dir, rel)
	w.addCopilot(dir, rel)
}

func (w *repoWalk) addClaude(dir, rel string) {
	claudeDir := filepath.Join(dir, claudeDirName)
	for _, p := range []string{filepath.Join(dir, claudeFileName), filepath.Join(claudeDir, claudeFileName)} {
		if p != filepath.Join(w.c.opts.ClaudeDir, claudeFileName) {
			w.c.addInstructions(w.s, p, placed(always(ToolClaude, ToolCopilot), rel))
		}
	}
	local := placed(always(ToolClaude), rel)
	if rel == "" {
		local.loads = LoadsLocal
	}
	w.c.addInstructions(w.s, filepath.Join(dir, localFileName), local)
	if claudeDir == filepath.Clean(w.c.opts.ClaudeDir) {
		return
	}
	for _, p := range w.c.markdownFiles(w.s, filepath.Join(claudeDir, rulesDirName), markdownSuffix) {
		if w.c.ctx.Err() != nil {
			return
		}
		w.c.addInstructions(w.s, p, w.c.ruleEntry(w.s, p, rel))
	}
}

// addAgents records AGENTS.md files. Claude reads one only where no CLAUDE.md
// takes its place.
func (w *repoWalk) addAgents(dir, rel string) {
	tools := []Tool{ToolCopilot}
	if !w.hasMemory && (rel == "" || !w.c.hasMemory(dir)) {
		tools = []Tool{ToolClaude, ToolCopilot}
	}
	w.c.addInstructions(w.s, filepath.Join(dir, agentsFileName), placed(always(tools...), rel))
	if len(tools) > 1 {
		claudeOnly := placed(always(ToolClaude), rel)
		w.c.addInstructions(w.s, filepath.Join(dir, claudeDirName, agentsFileName), claudeOnly)
	}
}

func (w *repoWalk) addCopilot(dir, rel string) {
	github := filepath.Join(dir, githubDirName)
	if rel == "" {
		w.c.addInstructions(w.s, filepath.Join(github, copilotFileName), always(ToolCopilot))
	}
	for _, p := range w.c.markdownFiles(w.s, filepath.Join(github, instructionsDirName), instructionsSuffix) {
		if w.c.ctx.Err() != nil {
			return
		}
		w.c.add(w.s, p, w.c.applyToEntry(w.s, p, rel), w.s.trust())
	}
}

// shareLinked adds Claude to a file that is the same one as a file Claude
// reads, as with a CLAUDE.md that is a symlink to AGENTS.md.
func (c *collector) shareLinked(s *scope) {
	read := map[string]bool{}
	for id := range s.own {
		if f := c.files[id]; f.resolved != "" && slices.Contains(f.Tools, ToolClaude) {
			read[f.resolved] = true
		}
	}
	for id := range s.own {
		if f := c.files[id]; read[f.resolved] {
			f.Tools = union(f.Tools, []Tool{ToolClaude})
		}
	}
}

// startTokens adds up what a session in the repository starts with, counting a
// file reached by two names once.
func (c *collector) startTokens(user, repo *scope) map[Tool]int {
	tokens := map[Tool]int{}
	for _, tool := range []Tool{ToolClaude, ToolCopilot} {
		counted := map[string]bool{}
		tokens[tool] = 0
		for _, ids := range []map[string]bool{user.start[tool], repo.start[tool]} {
			for id := range ids {
				f := c.files[id]
				key := f.resolved
				if key == "" || counted[key] {
					continue
				}
				counted[key] = true
				tokens[tool] += f.Tokens
			}
		}
	}
	return tokens
}

func hasAutomation(root string) bool {
	for _, name := range taskfiles {
		if present(filepath.Join(root, name)) {
			return true
		}
	}
	for _, pattern := range workflowPatterns {
		matches, err := filepath.Glob(filepath.Join(root, githubDirName, "workflows", pattern))
		if err == nil && len(matches) > 0 {
			return true
		}
	}
	return false
}
