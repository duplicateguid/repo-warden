package instructions

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

const (
	// maxGlobBytes and maxGlobWork bound what matching one glob against the
	// repository's files can cost. Globs beyond them are not checked; one over
	// maxGlobBytes is not listed either (see maxPatterns).
	maxGlobBytes = 1 << 10
	maxGlobWork  = 16
	// globShare is how many bytes of a path cost a unit to match with a glob
	// of no work at all (see glob.cost).
	globShare = 32
	// globSpecials are the characters that are not themselves in a glob, and
	// globEnds those after which the rest of it may not be either.
	globSpecials = "*?[{}"
	globEnds     = "*?[]{},"
)

// glob is a pattern ready to be matched against the paths of a repository.
type glob struct {
	matcher *regexp.Regexp
	// prefix is what every path it matches starts with, and ends are the texts
	// one of which every such path ends with: what follows the last special
	// character, or each alternative of a "{a,b}" that the glob ends with.
	prefix string
	ends   []string
	// work is one, and one more for each run of stars and each alternative,
	// which the matcher follows side by side.
	work int
}

// cost is what matching a path of n bytes costs: the matcher's time for a byte
// grows with the square of the work.
func (g glob) cost(n int) int { return n * (g.work*g.work + 8) / globShare }

// endsOf lists the endings of the glob's matches.
func endsOf(pattern string) []string {
	if open := strings.LastIndexByte(pattern, '{'); open >= 0 && strings.HasSuffix(pattern, "}") {
		if inner := pattern[open+1 : len(pattern)-1]; !strings.ContainsAny(inner, globSpecials) {
			return strings.Split(inner, ",")
		}
	}
	return []string{pattern[strings.LastIndexAny(pattern, globEnds)+1:]}
}

// newGlob fails for a glob that is negated, oversized, malformed or costly to
// match, of which it cannot be told that it matches nothing.
func newGlob(pattern string) (glob, bool) {
	if strings.HasPrefix(pattern, "!") || len(pattern) > maxGlobBytes {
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
	matcher, err := globMatcher(pattern)
	g.matcher = matcher
	return g, err == nil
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
		if !matchesNothing(e.ctx, tree, f.BaseDir(), pattern) {
			continue
		}
		text := fmt.Sprintf("%s applies to %q, which matches no file.", shownName(f), shorten(pattern))
		if !found.add(KindBroken, f, "glob:"+pattern, text) {
			return
		}
	}
}

// matchesNothing is false wherever that cannot be told: a glob that newGlob
// refuses, a repository that is not listed in full, a scope out of budget, or a
// done ctx.
func matchesNothing(ctx context.Context, tree *repoTree, baseDir, pattern string) bool {
	if len(pattern) > maxGlobBytes || !tree.scope.m.spend(globCost+globCompileCost*len(pattern)) {
		return false
	}
	g, ok := newGlob(pattern)
	if !ok {
		return false
	}
	tree.list(ctx)
	found, told := tree.match(ctx, g, baseDir)
	return told && !found && !tree.partial
}

// globMatcher turns a glob into an expression over a slash-separated relative
// path: "**" spans directories, "*" and "?" stay within one, "{a,b}" is either
// and "[...]" is one of a set.
func globMatcher(pattern string) (*regexp.Regexp, error) {
	var out strings.Builder
	out.WriteString("^")
	braces := 0
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '*':
			expr, used := starExpr(pattern, i)
			out.WriteString(expr)
			i += used - 1
		case '?':
			out.WriteString("[^/]")
		case '[':
			expr, used := classExpr(pattern[i:])
			out.WriteString(expr)
			i += used - 1
		case '{':
			braces++
			out.WriteString("(?:")
		case '}':
			braces--
			out.WriteString(")")
		case ',':
			if braces > 0 {
				out.WriteString("|")
				continue
			}
			out.WriteString(",")
		default:
			out.WriteString(regexp.QuoteMeta(string([]byte{c})))
		}
	}
	out.WriteString("$")
	return regexp.Compile(out.String())
}

// starExpr translates the stars at i, and says how many bytes it used.
func starExpr(pattern string, i int) (string, int) {
	if !strings.HasPrefix(pattern[i:], matchAll) {
		return "[^/]*", 1
	}
	wholeSegment := i == 0 || pattern[i-1] == '/'
	switch {
	case wholeSegment && strings.HasPrefix(pattern[i:], matchAll+"/"):
		return "(?:.*/)?", len(matchAll) + 1
	case wholeSegment && i+len(matchAll) == len(pattern):
		return ".*", len(matchAll)
	default:
		return "[^/]*", len(matchAll)
	}
}

// classExpr translates the set that opens rest; a "[" that is never closed is
// an ordinary character.
func classExpr(rest string) (string, int) {
	end := strings.IndexByte(rest, ']')
	if end < 2 {
		return `\[`, 1
	}
	body := strings.ReplaceAll(rest[1:end], `\`, `\\`)
	if negated, ok := strings.CutPrefix(body, "!"); ok {
		body = "^" + negated
	}
	return "[" + body + "]", end + 1
}
