package instructions

import (
	"path/filepath"
	"slices"
)

const matchAll = "**"

// discoverUser records the user-level files of both tools and returns what they
// reach together, which every repository's sessions share. Each directory has a
// budget of its own, and both are one owner, the user.
func (c *collector) discoverUser() views {
	claude := newScope(c.opts.ClaudeDir, "")
	c.begin(claude)
	c.addInstructions(claude, filepath.Join(c.opts.ClaudeDir, claudeFileName), always(ToolClaude))
	for _, path := range c.markdownFiles(claude, filepath.Join(c.opts.ClaudeDir, rulesDirName), markdownSuffix) {
		if c.ctx.Err() != nil {
			break
		}
		c.addInstructions(claude, path, c.ruleEntry(claude, path, ""))
	}
	c.followImports(claude)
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
	c.followImports(copilot)
	c.userPartial = c.userPartial || c.stopped() || copilot.partial
	c.reached[""] = claude.views.merge(copilot.views)
	return c.reached[""]
}

// addInstructions records the file if it is there, and has its imports followed
// once the scope's own files are listed.
func (c *collector) addInstructions(s *scope, path string, e entry) {
	if !c.w.present(path) {
		return
	}
	if v, readable := c.add(s, path, e, s.trust()); readable {
		s.placed = append(s.placed, placement{v, e})
	}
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
	fm := c.readFrontmatter(s, path)
	e := onDemand(fm.ApplyTo, ToolCopilot)
	e.baseDir = dir
	if slices.Contains(fm.ApplyTo, matchAll) && dir == "" {
		e = always(ToolCopilot)
	}
	e.reviewOnly = fm.reviewOnly
	return e
}

// placed turns e into a file that loads on demand when it is in a subdirectory.
func placed(e entry, dir string) entry {
	if dir == "" {
		return e
	}
	return onDemand([]string{dir + "/" + matchAll}, e.tools...)
}
