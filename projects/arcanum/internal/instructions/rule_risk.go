package instructions

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// secretPattern is a well-known shape of credential.
type secretPattern struct {
	what string
	re   *regexp.Regexp
}

// secretStart keeps a prefix from matching inside a longer word.
const secretStart = `(?:^|[^A-Za-z0-9_-])`

var secretPatterns = []secretPattern{
	newSecretPattern("an AWS access key", `(?:AKIA|ASIA)[0-9A-Z]{16}`),
	newSecretPattern("a GitHub token", `(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{22,})`),
	newSecretPattern("a GitLab token", `glpat-[A-Za-z0-9_-]{20,}`),
	newSecretPattern("an Anthropic API key", `sk-ant-[A-Za-z0-9_-]{20,}`),
	newSecretPattern("an API key", `sk-(?:proj-|svcacct-)?[A-Za-z0-9_-]{32,}`),
	newSecretPattern("a Slack token", `xox[abprs]-[A-Za-z0-9-]{10,}`),
	newSecretPattern("a Google API key", `AIza[0-9A-Za-z_-]{35}`),
	newSecretPattern("an npm token", `npm_[A-Za-z0-9]{36}`),
	{"a private key", regexp.MustCompile(`(-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----)`)},
}

func newSecretPattern(what, expr string) secretPattern {
	return secretPattern{what, regexp.MustCompile(secretStart + `(` + expr + `)`)}
}

// placeholders mark an example that only has the shape of a credential.
var placeholders = []string{"xxxx", "XXXX", "EXAMPLE", "..."}

// secretIn says what sort of credential the line seems to hold, or nothing.
func secretIn(line string) string {
	for _, pattern := range secretPatterns {
		for _, match := range pattern.re.FindAllStringSubmatch(line, -1) {
			if isSecret(match[1]) {
				return pattern.what
			}
		}
	}
	return ""
}

// isSecret rules out placeholders, and words that happen to start like a key.
func isSecret(value string) bool {
	for _, placeholder := range placeholders {
		if strings.Contains(value, placeholder) {
			return false
		}
	}
	return strings.HasPrefix(value, "-----") || strings.ContainsFunc(value, unicode.IsDigit)
}

// riskFindings reports lines that seem to hold a credential. The text names the
// line and never the value.
func riskFindings(ctx context.Context, r Report) []Finding {
	var findings []Finding
	for _, f := range r.Files {
		text, ok := readText(f)
		if !ok {
			continue
		}
		for i, line := range strings.Split(text, "\n") {
			if ctx.Err() != nil {
				return findings
			}
			what := secretIn(line)
			if what == "" {
				continue
			}
			message := fmt.Sprintf("Line %d of %s looks like it holds %s.", i+1, shownName(f), what)
			findings = append(findings, fileFinding(KindRisk, f, "line:"+strconv.Itoa(i+1), message))
		}
	}
	return findings
}
