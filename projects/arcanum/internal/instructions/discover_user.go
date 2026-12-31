package instructions

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// maxRuleDepth bounds the walk of a rules directory.
	maxRuleDepth = 8
	matchAll     = "**"
)

// discoverUser records the user-level files of both tools and returns their
// scope, whose start sets every repository's sessions share.
func (c *collector) discoverUser() *scope {
	claude := newScope(c.opts.ClaudeDir, "")
	c.addInstructions(claude, filepath.Join(c.opts.ClaudeDir, claudeFileName), always(ToolClaude))
	for _, path := range markdownFiles(filepath.Join(c.opts.ClaudeDir, rulesDirName), markdownSuffix) {
		c.addInstructions(claude, path, c.ruleEntry(claude, path, ""))
	}
	copilot := newScope(c.opts.CopilotDir, "")
	c.addInstructions(copilot, filepath.Join(c.opts.CopilotDir, copilotFileName), always(ToolCopilot))
	for _, path := range markdownFiles(filepath.Join(c.opts.CopilotDir, instructionsDirName), instructionsSuffix) {
		c.add(copilot, path, c.applyToEntry(copilot, path, ""))
	}
	for tool, ids := range copilot.start {
		for id := range ids {
			claude.start[tool][id] = true
		}
	}
	return claude
}

// addInstructions records the file if it is there, and what it imports.
func (c *collector) addInstructions(s *scope, path string, e entry) {
	if !present(path) {
		return
	}
	c.expand(s, c.add(s, path, e), e)
}

// ruleEntry is how a .claude rule loads: at launch, or for its paths. A rule of
// a subdirectory without paths loads for that directory.
func (c *collector) ruleEntry(s *scope, path, dir string) entry {
	paths := c.readFrontmatter(s, path).Paths
	if len(paths) > 0 {
		e := onDemand(paths, ToolClaude)
		e.baseDir = dir
		return e
	}
	return placed(always(ToolClaude), dir)
}

// applyToEntry is how a Copilot *.instructions.md file loads.
func (c *collector) applyToEntry(s *scope, path, dir string) entry {
	patterns := c.readFrontmatter(s, path).ApplyTo
	if slices.Contains(patterns, matchAll) && dir == "" {
		return always(ToolCopilot)
	}
	e := onDemand(patterns, ToolCopilot)
	e.baseDir = dir
	return e
}

// placed turns e into a file that loads on demand when it is in a subdirectory.
func placed(e entry, dir string) entry {
	if dir == "" {
		return e
	}
	return onDemand([]string{dir + "/" + matchAll}, e.tools...)
}

// markdownFiles lists the files with the suffix under dir, following symlinked
// directories once each.
func markdownFiles(dir, suffix string) []string {
	var files []string
	seen := map[string]bool{}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		resolved := resolve(dir)
		if depth > maxRuleDepth || resolved == "" || seen[resolved] {
			return
		}
		seen[resolved] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			path := filepath.Join(dir, e.Name())
			switch {
			case isDir(path):
				walk(path, depth+1)
			case strings.HasSuffix(e.Name(), suffix) && present(path):
				files = append(files, path)
			}
		}
	}
	walk(dir, 0)
	return files
}
