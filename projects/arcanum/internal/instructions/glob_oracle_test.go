package instructions

import (
	"regexp"
	"strings"
)

// The translation of a glob into a regular expression that matched globs
// before they had a program of their own. The tests hold the program to it.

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
