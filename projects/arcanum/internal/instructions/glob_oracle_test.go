package instructions

import (
	"regexp"
	"slices"
	"strings"
)

// The translation of a glob into a regular expression that matched globs
// before they had a program of their own. The tests hold the program to it.

// globMatcher turns a glob into an expression over a slash-separated relative
// path: "**" spans directories, "*" and "?" stay within one, "{a,b}" is either,
// braces without a comma are themselves and "[...]" is one of a set.
func globMatcher(pattern string) (*regexp.Regexp, error) {
	var out strings.Builder
	out.WriteString("^")
	// groups holds, for each brace that is open, whether it began alternatives.
	var groups []bool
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
			groups = append(groups, hasAlternatives(pattern[i:]))
			out.WriteString(map[bool]string{true: "(?:", false: `\{`}[groups[len(groups)-1]])
		case '}':
			if n := len(groups); n > 0 {
				out.WriteString(map[bool]string{true: ")", false: `\}`}[groups[n-1]])
				groups = groups[:n-1]
				continue
			}
			out.WriteString(")")
		case ',':
			if slices.Contains(groups, true) {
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

// hasAlternatives reports whether the brace that opens rest is closed, with a
// comma of its own before that.
func hasAlternatives(rest string) bool {
	depth, comma := 0, false
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '[':
			_, used := classExpr(rest[i:])
			i += used - 1
		case '{':
			depth++
		case ',':
			comma = comma || depth == 1
		case '}':
			if depth--; depth == 0 {
				return comma
			}
		}
	}
	return false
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
