package instructions

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
)

const (
	// maxGlobBytes and maxGlobWork bound what matching one glob against the
	// repository's files can cost. Globs beyond them are not checked; one over
	// maxGlobBytes is not listed either (see maxPatterns).
	maxGlobBytes = 1 << 10
	maxGlobWork  = 16
	// globStepShare is how many instructions of a glob's program cost a unit.
	globStepShare = 16
	// globSpecials are the characters that are not themselves in a glob, and
	// globEnds those after which the rest of it may not be either.
	globSpecials = "*?[{}"
	globEnds     = "*?[]{},"
)

// glob is a pattern ready to be matched against the paths of a repository.
type glob struct {
	program *globProgram
	// text is the pattern without the "./" or "/" it may start with.
	text string
	// prefix is what every path it matches starts with, and ends are the texts
	// one of which every such path ends with: what follows the last special
	// character, or each alternative of a "{a,b}" that the glob ends with.
	prefix string
	ends   []string
	// work is one, and one more for each run of stars and each alternative.
	// It bounds how involved a glob may be; what matching costs is counted as
	// it is done.
	work int
}

// endsOf lists the endings of the glob's matches.
func endsOf(pattern string) []string {
	// A brace inside a set is a character, and not the start of alternatives.
	if open := strings.LastIndexByte(pattern, '{'); open >= 0 && strings.HasSuffix(pattern, "}") && !strings.Contains(pattern, "[") {
		// Without a comma the braces are characters of the name.
		if inner := pattern[open+1 : len(pattern)-1]; !strings.ContainsAny(inner, globSpecials) && strings.Contains(inner, ",") {
			return strings.Split(inner, ",")
		}
	}
	return []string{pattern[strings.LastIndexAny(pattern, globEnds)+1:]}
}

// newGlob fails for a glob that is negated, oversized, malformed or costly to
// match, of which it cannot be told that it matches nothing.
func newGlob(pattern string) (glob, bool) {
	if strings.HasPrefix(pattern, "!") || strings.HasSuffix(pattern, "/") || len(pattern) > maxGlobBytes {
		return glob{}, false
	}
	pattern = strings.TrimPrefix(strings.TrimPrefix(pattern, "./"), "/")
	g := glob{text: pattern, prefix: pattern, work: 1 + strings.Count(pattern, ",")}
	for i := range len(pattern) {
		if pattern[i] == '*' && (i == 0 || pattern[i-1] != '*') {
			g.work++
		}
	}
	if g.work > maxGlobWork {
		return glob{}, false
	}
	if i := strings.IndexAny(pattern, globSpecials); i >= 0 {
		g.prefix = pattern[:i]
	}
	g.ends = endsOf(pattern)
	program, ok := compileGlob(pattern)
	g.program = program
	return g, ok
}

// unmatchedPatterns adds the globs of a file that no file of its repository
// matches.
func (e *evaluation) unmatchedPatterns(found *findings, f File) {
	tree := found.s.tree
	if f.Loads != LoadsPaths || tree == nil {
		return
	}
	for _, pattern := range f.Patterns[:min(len(f.Patterns), maxPatterns)] {
		if e.stopped(found.s) {
			return
		}
		if holds(pattern, f.Name) || !unmatched(e.ctx, tree, f.BaseDir(), pattern) {
			continue
		}
		text := fmt.Sprintf("%s applies to %q, which matches no file.", shownName(f), shorten(pattern))
		if !found.add(KindBroken, f, "glob:"+pattern, text) {
			return
		}
	}
}

// unmatched reports that the pattern matches nothing. One with a comma outside
// braces is an item of a list, which a tool may also read as several: none of
// those may match anything either.
func unmatched(ctx context.Context, tree *repoTree, baseDir, pattern string) bool {
	return matchesNothing(ctx, tree, baseDir, pattern) && !slices.ContainsFunc(splitPatterns(pattern), func(part string) bool {
		return part != pattern && !matchesNothing(ctx, tree, baseDir, part)
	})
}

// holds reports that the pattern is for all of a directory that the file is
// in, as that of a file placed in a subdirectory is. It is not read as a glob:
// the directory may be named like one, "[slug]" for instance.
func holds(pattern, name string) bool {
	dir, all := strings.CutSuffix(pattern, matchAll)
	return all && strings.HasSuffix(dir, "/") && strings.HasPrefix(name, dir)
}

// namesUnlisted reports whether a part of the path or glob is a directory that
// is not looked in, where its files would be.
func namesUnlisted(pattern string) bool {
	parent := ""
	for part := range strings.SplitSeq(pattern, "/") {
		if unlisted(parent, part) {
			return true
		}
		parent = part
	}
	return false
}

// matchesNothing is false wherever that cannot be told: a glob that newGlob
// refuses, a repository that is not listed in full, a glob that could match in a
// directory that was not looked in, a scope out of budget, or a done ctx. It is
// false too for a glob that names a listed directory, and for one with a "[...]"
// that is also the name of something there.
func matchesNothing(ctx context.Context, tree *repoTree, baseDir, pattern string) bool {
	if len(pattern) > maxGlobBytes || !tree.scope.m.spend(globCost+globCompileCost*len(pattern)+len(baseDir)) {
		return false
	}
	g, ok := newGlob(pattern)
	if !ok || namesUnlisted(dirPrefix(baseDir)+pattern) {
		return false
	}
	tree.list(ctx)
	found, told := tree.match(ctx, g, baseDir)
	return told && !found && !tree.partial && tree.ruledOut(g, dirPrefix(baseDir), pattern)
}

// ruledOut reports that a glob which matches no listed file is not for files
// that were not looked at, or for a directory or a name that it spells
// literally.
func (t *repoTree) ruledOut(g glob, base, pattern string) bool {
	if t.listsDir(base + g.text + "/") {
		return false
	}
	if reached, told := t.reachesSkipped(g.program, base); reached || !told {
		return false
	}
	named, told := t.holdsName(base, setParts(pattern))
	return told && !named
}

// reachesSkipped reports whether the glob could match a file in a directory
// that was not looked in. Each of those costs a unit to pass, whether or not it
// is under base, since a repository may have as many as it has entries.
func (t *repoTree) reachesSkipped(p *globProgram, base string) (reached, told bool) {
	for _, rel := range t.skipped {
		if !t.scope.m.spend(1) {
			return false, false
		}
		rest, under := strings.CutPrefix(rel, base)
		if !under {
			continue
		}
		if reached, told = p.reaches(t.scope.m, rest); reached || !told {
			return reached, told
		}
	}
	return false, true
}

// setParts are the parts of the glob that have a "[...]" in them. A directory
// or a file may be named just so, "[slug]" for instance, and the glob then
// means that name, whatever a tool makes of the brackets.
func setParts(pattern string) map[string]bool {
	parts := map[string]bool{}
	for part := range strings.SplitSeq(pattern, "/") {
		open := strings.IndexByte(part, '[')
		if open >= 0 && strings.IndexByte(part[open:], ']') > 1 {
			parts[part] = true
		}
	}
	return parts
}

// holdsName reports whether a directory or a file under base has one of the
// names.
func (t *repoTree) holdsName(base string, names map[string]bool) (held, told bool) {
	if len(names) == 0 {
		return false, true
	}
	for _, dir := range t.dirs {
		rest, under := strings.CutPrefix(dir.rel, base)
		if !t.scope.m.spend(1 + len(dir.files) + len(rest)/lookupShare) {
			return false, false
		}
		if under && (names[path.Base(rest)] || slices.ContainsFunc(dir.files, func(name string) bool { return names[name] })) {
			return true, true
		}
	}
	return false, true
}
