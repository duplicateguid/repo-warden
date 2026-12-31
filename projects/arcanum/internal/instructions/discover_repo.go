package instructions

import (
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
	workflowSuffixes = []string{".yml", ".yaml"}
)

// names are the entries of a directory, in lower case, since some file systems
// ignore case. They save looking for files that cannot be there.
type names map[string]bool

func namesOf(entries []dirEntry) names {
	n := names{}
	for _, e := range entries {
		n[strings.ToLower(e.name)] = true
	}
	return n
}

// has reports whether the directory may hold name. Nil holds anything.
func (n names) has(name string) bool { return n == nil || n[strings.ToLower(name)] }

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
	c.begin(s)
	if s.resolvedRoot != "" {
		w := &repoWalk{c: c, s: s, hasMemory: c.memoryAtOrAbove(input.Path)}
		w.walk("")
	}
	c.shareLinked(s)
	repo := Repo{
		RepoID:      input.ID,
		FileIDs:     []string{},
		Sessions30d: c.sessions30d(input.Path),
		Tokens:      c.startTokens(user, s),
		path:        input.Path,
		automation:  c.hasAutomation(s),
		Partial:     c.stopped() || s.partial,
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

// hasMemory reports whether dir has a CLAUDE.md of its own. in is what dir
// holds, if that is known.
func (c *collector) hasMemory(dir string, in names) bool {
	userFile := filepath.Join(c.opts.ClaudeDir, claudeFileName)
	return slices.ContainsFunc(claudeMemory(dir), func(p string) bool {
		return p != userFile && c.holdsFile(dir, p, in)
	})
}

// holdsFile reports whether there is a file at path, which is under dir. It
// looks only if the first part of the way there is among what dir holds.
func (c *collector) holdsFile(dir, path string, in names) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	first, _, _ := strings.Cut(rel, separator)
	return in.has(first) && c.w.present(path)
}

// memoryAtOrAbove looks at root and its ancestors up to the home directory.
func (c *collector) memoryAtOrAbove(root string) bool {
	if c.hasMemory(root, nil) {
		return true
	}
	if _, ok := within(c.opts.Home, root); !ok {
		return false
	}
	for dir := root; dir != filepath.Clean(c.opts.Home); {
		dir = filepath.Dir(dir)
		if c.hasMemory(dir, nil) {
			return true
		}
	}
	return false
}

// walk visits the directory at rel, a path with forward slashes from the root,
// and those below it, leaving out other repositories and linked worktrees. It
// stops once the scope is stopped, and at the limit of directories, which
// leaves the repository partial: it is then not said to have no instruction
// file. The directories are real ones, so that the root with its links followed
// leads to them.
func (w *repoWalk) walk(rel string) {
	w.dirs++
	if w.dirs > w.c.maxDirs {
		w.s.partial = true
		return
	}
	if w.c.stopped() {
		return
	}
	entries, complete := w.c.m.readDir(filepath.Join(w.s.resolvedRoot, filepath.FromSlash(rel)), maxDirEntries)
	if len(entries) >= maxDirEntries {
		w.s.partial = true
	}
	in := namesOf(entries)
	if rel != "" && in.has(gitName) {
		return
	}
	if !complete {
		// What was not listed may be there.
		in = nil
	}
	w.visit(filepath.Join(w.s.root, filepath.FromSlash(rel)), rel, in)
	for _, e := range entries {
		if !e.mode.IsDir() || strings.HasPrefix(e.name, ".") || skippedDirs[e.name] {
			continue
		}
		w.walk(path.Join(rel, e.name))
	}
}

// visit records the files of one directory, which holds in. Claude's come
// first, so that what they import is known before AGENTS.md is placed.
func (w *repoWalk) visit(dir, rel string, in names) {
	w.addClaude(dir, rel, in)
	w.addAgents(dir, rel, in)
	w.addCopilot(dir, rel, in)
}

func (w *repoWalk) addClaude(dir, rel string, in names) {
	claudeDir := filepath.Join(dir, claudeDirName)
	for _, p := range []string{filepath.Join(dir, claudeFileName), filepath.Join(claudeDir, claudeFileName)} {
		if p != filepath.Join(w.c.opts.ClaudeDir, claudeFileName) && w.c.holdsFile(dir, p, in) {
			w.c.addInstructions(w.s, p, placed(always(ToolClaude, ToolCopilot), rel))
		}
	}
	local := placed(always(ToolClaude), rel)
	if rel == "" {
		local.loads = LoadsLocal
	}
	if in.has(localFileName) {
		w.c.addInstructions(w.s, filepath.Join(dir, localFileName), local)
	}
	if claudeDir == filepath.Clean(w.c.opts.ClaudeDir) || !in.has(claudeDirName) {
		return
	}
	for _, p := range w.c.markdownFiles(w.s, filepath.Join(claudeDir, rulesDirName), markdownSuffix) {
		if w.c.stopped() {
			return
		}
		w.c.addInstructions(w.s, p, w.c.ruleEntry(w.s, p, rel))
	}
}

// addAgents records AGENTS.md files. Claude reads one only where no CLAUDE.md
// takes its place.
func (w *repoWalk) addAgents(dir, rel string, in names) {
	tools := []Tool{ToolCopilot}
	if !w.hasMemory && (rel == "" || !w.c.hasMemory(dir, in)) {
		tools = []Tool{ToolClaude, ToolCopilot}
	}
	if in.has(agentsFileName) {
		w.c.addInstructions(w.s, filepath.Join(dir, agentsFileName), placed(always(tools...), rel))
	}
	if len(tools) > 1 && in.has(claudeDirName) {
		claudeOnly := placed(always(ToolClaude), rel)
		w.c.addInstructions(w.s, filepath.Join(dir, claudeDirName, agentsFileName), claudeOnly)
	}
}

func (w *repoWalk) addCopilot(dir, rel string, in names) {
	if !in.has(githubDirName) {
		return
	}
	github := filepath.Join(dir, githubDirName)
	if rel == "" {
		w.c.addInstructions(w.s, filepath.Join(github, copilotFileName), always(ToolCopilot))
	}
	for _, p := range w.c.markdownFiles(w.s, filepath.Join(github, instructionsDirName), instructionsSuffix) {
		if w.c.stopped() {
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

// hasAutomation reports a Taskfile, a Makefile or a CI workflow in the scope's
// repository. A workflows directory that a link takes out of the repository
// is not looked into, so that the report does not tell what is there.
func (c *collector) hasAutomation(s *scope) bool {
	for _, name := range taskfiles {
		if c.w.presentIn(s.resolvedRoot, filepath.Join(s.root, name)) {
			return true
		}
	}
	workflows := c.w.walk(filepath.Join(s.root, githubDirName, "workflows"))
	if _, inside := within(s.resolvedRoot, workflows.resolved); !workflows.dir || !inside {
		return false
	}
	entries, _ := c.m.readDir(workflows.resolved, maxDirEntries)
	return slices.ContainsFunc(entries, func(e dirEntry) bool {
		return slices.Contains(workflowSuffixes, filepath.Ext(e.name))
	})
}
