package instructions

import (
	"context"
	"fmt"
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
		if inner := pattern[open+1 : len(pattern)-1]; !strings.ContainsAny(inner, globSpecials) {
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
	g := glob{prefix: pattern, work: 1 + strings.Count(pattern, ",")}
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
		if holds(pattern, f.Name) || !matchesNothing(e.ctx, tree, f.BaseDir(), pattern) {
			continue
		}
		text := fmt.Sprintf("%s applies to %q, which matches no file.", shownName(f), shorten(pattern))
		if !found.add(KindBroken, f, "glob:"+pattern, text) {
			return
		}
	}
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
	for part := range strings.SplitSeq(pattern, "/") {
		if unlistedDirs[part] {
			return true
		}
	}
	return false
}

// matchesNothing is false wherever that cannot be told: a glob that newGlob
// refuses, a repository that is not listed in full, a scope out of budget, or a
// done ctx.
func matchesNothing(ctx context.Context, tree *repoTree, baseDir, pattern string) bool {
	if len(pattern) > maxGlobBytes || !tree.scope.m.spend(globCost+globCompileCost*len(pattern)+len(baseDir)) {
		return false
	}
	g, ok := newGlob(pattern)
	if !ok || namesUnlisted(baseDir) || namesUnlisted(pattern) {
		return false
	}
	tree.list(ctx)
	found, told := tree.match(ctx, g, baseDir)
	return told && !found && !tree.partial
}
