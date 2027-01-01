package instructions

import (
	"context"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// What the fixes with no agent ask of the load rules.

// PointsToAgents reports whether text, of a file in dir of a repository (with
// forward slashes, "." for the root), holds nothing but a pointer to the
// AGENTS.md at the root. Such a file holds nothing to move or to remove.
func PointsToAgents(dir, text string) bool { return onlyPointsToAgents(dir, text) }

// LinksToAgents reports whether any line of prose in text, of a file in dir,
// imports or links to the AGENTS.md at the root, which has Claude Code read it.
func LinksToAgents(dir, text string) bool {
	return slices.ContainsFunc(proseLines(text), func(line string) bool {
		return line != "" && leadsToAgents(dir, line)
	})
}

// StripImports takes out of text, of a file in dir, each line that is only an
// "@path" import of one of the files drop names, relative to the root of the
// repository. One in a code block stays.
func StripImports(dir, text string, drop map[string]bool) string {
	lines := strings.Split(text, "\n")
	prose := proseLines(text)
	kept := lines[:0]
	for i, line := range lines {
		ref, isImport := strings.CutPrefix(strings.TrimSpace(prose[i]), "@")
		if isImport && !strings.ContainsAny(ref, " \t") && !path.IsAbs(ref) && drop[path.Join(dir, ref)] {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// MemoryAbove reports whether a directory above the repository at root, up to
// the home, has a CLAUDE.md or CLAUDE.local.md of its own, which keeps Claude
// Code from reading the repository's AGENTS.md by default.
func MemoryAbove(ctx context.Context, root string, opts Options) bool {
	c := newCollector(ctx, opts.withDefaults())
	c.begin(newScope(root, ""))
	return c.memoryAtOrAbove(filepath.Dir(root))
}
