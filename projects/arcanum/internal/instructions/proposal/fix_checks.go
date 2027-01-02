package proposal

import (
	"context"
	"path"
	"slices"
	"strings"

	"udit.ca/arcanum/internal/instructions"
)

// The load rules, as they would be once a fix is made.

// checkImports refuses to take away a file that one that stays imports.
func (fx *fixing) checkImports() error {
	for _, f := range fx.env.Report.Files {
		kept, moves := fx.keptText(f)
		if !moves {
			continue
		}
		for _, i := range f.Imports() {
			for _, s := range fx.sources {
				if i.Path == s.file.Path() && kept(i.Ref) {
					return refused("%s imports %s, which would be gone", fx.env.Display(f.Path()), s.file.Name)
				}
			}
		}
	}
	return nil
}

// keptText says of a file's import whether it is still written somewhere once
// the fix is made, and false for a file whose whole text goes.
func (fx *fixing) keptText(f instructions.File) (keeps func(ref string) bool, ok bool) {
	i := slices.IndexFunc(fx.sources, func(s source) bool { return s.file.ID == f.ID })
	if i < 0 {
		return func(string) bool { return true }, true
	}
	if fx.kind != FixMigrate {
		return nil, false
	}
	// A line that only imports another source is left out of what is moved.
	body := movedBody(f.Name, fx.sources[i].data, fx.dropped())
	return func(ref string) bool { return strings.Contains(body, "@"+ref) }, true
}

// dropped are the files whose import lines a migration leaves out.
func (fx *fixing) dropped() map[string]bool {
	drop := map[string]bool{agentsFileName: true}
	for _, s := range fx.sources {
		drop[s.file.Name] = true
	}
	return drop
}

// claudeReadsAgents reports whether Claude Code reads the root AGENTS.md once
// the sources are gone: where no CLAUDE.md is at the root or above, or where one
// that stays leads to it.
func (fx *fixing) claudeReadsAgents(moved movedText) bool {
	if fx.agents == nil && moved.change == nil {
		return false
	}
	blocked := false
	for _, f := range fx.files {
		if !slices.Contains(memoryNames, f.Name) || fx.removed(f.ID) {
			continue
		}
		blocked = true
		if fx.leadsToAgents(f) {
			return true
		}
	}
	opts := instructions.Options{Home: fx.env.Home, ClaudeDir: fx.env.ToolDirs[instructions.ToolClaude]}
	return !blocked && !instructions.MemoryAbove(context.Background(), fx.repo.Path(), opts)
}

func (fx *fixing) leadsToAgents(f instructions.File) bool {
	if fx.agents != nil && f.ResolvedPath() == fx.agents.ResolvedPath() {
		return true
	}
	data, _, err := f.Read()
	return err == nil && instructions.LinksToAgents(path.Dir(f.Name), string(data))
}

// checkClaude refuses a fix that takes from Claude Code what it read, and a
// migration that leaves it with no file.
func (fx *fixing) checkClaude(moved movedText, readsAgents bool) error {
	had, has := false, readsAgents
	for _, f := range fx.files {
		if !slices.Contains(f.Tools, instructions.ToolClaude) {
			continue
		}
		had = true
		has = has || f.Name != agentsFileName && !fx.removed(f.ID)
	}
	lost := moved.holds && !readsAgents && slices.ContainsFunc(fx.sources, func(s source) bool {
		return slices.Contains(s.file.Tools, instructions.ToolClaude)
	})
	switch {
	case lost:
		return refused("Claude would not read %s, so it would lose what is moved there: another CLAUDE.md here or above takes its place", agentsFileName)
	case !has && (had || fx.kind == FixMigrate):
		return refused("Claude would be left with no file to read here")
	}
	return nil
}

// checkTwice refuses a migration that has a tool start with a text both in
// AGENTS.md and in a file that stays.
func (fx *fixing) checkTwice(moved movedText, claudeReadsAgents bool) error {
	for _, f := range fx.files {
		if f.Name == agentsFileName || fx.removed(f.ID) || !readsBoth(f, claudeReadsAgents) {
			continue
		}
		data, _, err := f.Read()
		if err != nil {
			continue
		}
		kept := movedBody(f.Name, data, map[string]bool{agentsFileName: true})
		if kept != "" && slices.ContainsFunc(moved.bodies, func(body string) bool {
			return holdsBlock(kept, body) || holdsBlock(body, kept)
		}) {
			return refused("the text of %s would be loaded twice", f.Name)
		}
	}
	return nil
}

// readsBoth reports whether a tool starts with the file and with AGENTS.md.
// Copilot always reads AGENTS.md.
func readsBoth(f instructions.File, claudeReadsAgents bool) bool {
	return f.LoadedAtStart(instructions.ToolCopilot) ||
		claudeReadsAgents && f.LoadedAtStart(instructions.ToolClaude)
}
