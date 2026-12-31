package instructions

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	// maxTreeEntries bounds the listing of one repository's files.
	maxTreeEntries = 100000
	// maxGlobsPerFile and maxGlobBytes bound what matching one file's globs
	// against that listing can cost. Globs beyond them are not checked.
	maxGlobsPerFile = 100
	maxGlobBytes    = 1 << 10
)

// unlistedDirs are not looked in for the files a glob matches.
var unlistedDirs = map[string]bool{gitName: true, "node_modules": true, "worktrees": true}

// repoTree lists a repository's files, once and only when asked.
type repoTree struct {
	root   string
	listed bool
	files  []string
	// partial reports that not every file is listed, so that no glob can be
	// said to match nothing.
	partial bool
	entries int
}

func (t *repoTree) list(ctx context.Context) []string {
	if !t.listed {
		t.listed = true
		t.walk(ctx, t.root, "", nil)
	}
	return t.files
}

// walk lists the files under dir, following symlinked directories that stay in
// the repository. above holds the resolved directories being walked, which ends
// a loop of links.
func (t *repoTree) walk(ctx context.Context, dir, rel string, above []string) {
	resolved := resolve(dir)
	if slices.Contains(above, resolved) {
		return
	}
	if _, inside := within(resolve(t.root), resolved); !inside {
		t.partial = true
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.partial = true
		return
	}
	above = append(above, resolved)
	for _, e := range entries {
		t.entries++
		if t.entries > maxTreeEntries || ctx.Err() != nil {
			t.partial = true
			return
		}
		name := e.Name()
		sub := filepath.Join(dir, name)
		switch {
		case !isDir(sub):
			t.files = append(t.files, path.Join(rel, name))
		case !unlistedDirs[name]:
			t.walk(ctx, sub, path.Join(rel, name), above)
		}
	}
}

// unmatchedPatterns reports the globs of a file that no file of its repository
// matches.
func unmatchedPatterns(ctx context.Context, f File, tree *repoTree) []Finding {
	if f.Loads != LoadsPaths {
		return nil
	}
	var findings []Finding
	for _, pattern := range f.Patterns[:min(len(f.Patterns), maxGlobsPerFile)] {
		if ctx.Err() != nil {
			break
		}
		if !matchesNothing(ctx, tree, f.BaseDir(), pattern) {
			continue
		}
		text := fmt.Sprintf("%s applies to %q, which matches no file.", shownName(f), pattern)
		findings = append(findings, fileFinding(KindBroken, f, "glob:"+pattern, text))
	}
	return findings
}

// matchesNothing is false wherever that cannot be told: a negated or malformed
// or oversized glob, a repository that is not listed in full, or a done ctx.
func matchesNothing(ctx context.Context, tree *repoTree, baseDir, pattern string) bool {
	if strings.HasPrefix(pattern, "!") || len(pattern) > maxGlobBytes {
		return false
	}
	matcher, err := globMatcher(strings.TrimPrefix(strings.TrimPrefix(pattern, "./"), "/"))
	if err != nil {
		return false
	}
	found := slices.ContainsFunc(tree.list(ctx), func(file string) bool {
		if ctx.Err() != nil {
			return true
		}
		if baseDir != "" {
			rest, ok := strings.CutPrefix(file, baseDir+"/")
			return ok && matcher.MatchString(rest)
		}
		return matcher.MatchString(file)
	})
	return !found && !tree.partial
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
