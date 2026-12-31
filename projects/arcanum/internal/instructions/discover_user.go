package instructions

import (
	"path/filepath"
	"slices"
)

const matchAll = "**"

// discoverUser records the user-level files of both tools and returns their
// scope, whose start sets every repository's sessions share.
func (c *collector) discoverUser() *scope {
	claude := newScope(c.opts.ClaudeDir, "")
	c.begin(claude)
	c.addInstructions(claude, filepath.Join(c.opts.ClaudeDir, claudeFileName), always(ToolClaude))
	for _, path := range c.markdownFiles(claude, filepath.Join(c.opts.ClaudeDir, rulesDirName), markdownSuffix) {
		if c.ctx.Err() != nil {
			break
		}
		c.addInstructions(claude, path, c.ruleEntry(claude, path, ""))
	}
	c.userPartial = c.stopped() || claude.partial
	copilot := newScope(c.opts.CopilotDir, "")
	c.begin(copilot)
	c.addInstructions(copilot, filepath.Join(c.opts.CopilotDir, copilotFileName), always(ToolCopilot))
	for _, path := range c.markdownFiles(copilot, filepath.Join(c.opts.CopilotDir, instructionsDirName), instructionsSuffix) {
		if c.ctx.Err() != nil {
			break
		}
		c.add(copilot, path, c.applyToEntry(copilot, path, ""), copilot.trust())
	}
	c.userPartial = c.userPartial || c.stopped() || copilot.partial
	for tool, ids := range copilot.start {
		for id := range ids {
			claude.start[tool][id] = true
		}
	}
	return claude
}

// addInstructions records the file if it is there, and what it imports.
func (c *collector) addInstructions(s *scope, path string, e entry) {
	if !c.w.present(path) {
		return
	}
	c.expand(s, c.add(s, path, e, s.trust()), e)
}

// ruleEntry is how a .claude rule loads: at launch, or for its paths. A rule of
// a subdirectory without paths loads for that directory.
func (c *collector) ruleEntry(s *scope, path, dir string) entry {
	fm := c.readFrontmatter(s, path)
	if len(fm.Paths) > 0 || fm.unread {
		// Frontmatter that was not read in full may hold paths: the rule is not
		// taken to load at the start.
		e := onDemand(fm.Paths, ToolClaude)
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
