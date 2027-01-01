package instructions

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// secretPattern is a well-known shape of credential.
type secretPattern struct {
	what string
	re   *regexp.Regexp
	// marks are texts of which every match holds one. A line with none of them
	// is not matched against the pattern, which is the costly part.
	marks []string
}

// secretStart keeps a prefix from matching inside a longer word.
const secretStart = `(?:^|[^A-Za-z0-9_-])`

var secretPatterns = []secretPattern{
	newSecretPattern("an AWS access key", `(?:AKIA|ASIA)[0-9A-Z]{16}`, "AKIA", "ASIA"),
	newSecretPattern("a GitHub token", `(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{22,})`,
		"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"),
	newSecretPattern("a GitLab token", `glpat-[A-Za-z0-9_-]{20,}`, "glpat-"),
	newSecretPattern("an Anthropic API key", `sk-ant-[A-Za-z0-9_-]{20,}`, "sk-ant-"),
	newSecretPattern("an API key", `sk-(?:proj-|svcacct-)?[A-Za-z0-9_-]{32,}`, "sk-"),
	newSecretPattern("a Slack token", `xox[abprs]-[A-Za-z0-9-]{10,}`, "xox"),
	newSecretPattern("a Google API key", `AIza[0-9A-Za-z_-]{35}`, "AIza"),
	newSecretPattern("an npm token", `npm_[A-Za-z0-9]{36}`, "npm_"),
	{"a private key", regexp.MustCompile(`(-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----)`), []string{"-----BEGIN "}},
}

func newSecretPattern(what, expr string, marks ...string) secretPattern {
	return secretPattern{what, regexp.MustCompile(secretStart + `(` + expr + `)`), marks}
}

// marked reports whether the line holds a mark of the pattern.
func (p secretPattern) marked(line string) bool {
	return slices.ContainsFunc(p.marks, func(mark string) bool { return strings.Contains(line, mark) })
}

// secretIn says what sort of credential the line seems to hold, or nothing.
// Matching a pattern is paid for by m with the bytes of the line; told is false
// once that is refused, and the line is then not known to hold nothing.
func secretIn(m *meter, line string) (what string, told bool) {
	for _, pattern := range secretPatterns {
		if !pattern.marked(line) {
			continue
		}
		if !m.spend(len(line)) {
			return "", false
		}
		for _, match := range pattern.re.FindAllStringSubmatch(line, -1) {
			if isSecret(match[1]) {
				return pattern.what, true
			}
		}
	}
	return "", true
}

// placeholders mark an example that only has the shape of a credential.
var placeholders = []string{"xxxx", "XXXX", "EXAMPLE", "..."}

// isSecret rules out placeholders, and words that happen to start like a key.
func isSecret(value string) bool {
	for _, placeholder := range placeholders {
		if strings.Contains(value, placeholder) {
			return false
		}
	}
	return strings.HasPrefix(value, "-----") || strings.ContainsFunc(value, unicode.IsDigit)
}

// Risk is one line of a text that seems to hold a credential, as the Risk rule
// sees it. The value itself is not repeated.
type Risk struct {
	// Line is counted from 1.
	Line int `json:"line"`
	// What says what sort of credential it looks like, such as "a GitHub token".
	What string `json:"what"`
}

// RisksIn runs the Risk rule on a text that is in no file yet, and lists as many
// lines as the rule does for one file; cut reports that there are more. The caller
// bounds the length of the text.
func RisksIn(text string) (risks []Risk, cut bool) {
	risks = []Risk{}
	for i, line := range strings.Split(text, "\n") {
		what, _ := secretIn(nil, line)
		if what == "" {
			continue
		}
		if len(risks) == maxFindingsPerFile {
			return risks, true
		}
		risks = append(risks, Risk{Line: i + 1, What: what})
	}
	return risks, false
}

// riskFindings reports lines that seem to hold a credential. The text names the
// line and never the value.
func riskFindings(e *evaluation) []Finding {
	var all []Finding
	for _, f := range e.report.Files {
		if e.ctx.Err() != nil {
			break
		}
		if !f.unowned {
			all = append(all, e.riskIn(f)...)
		}
	}
	return append(all, e.foreignRisks()...)
}

// foreignRisks looks at the files that only scopes other than their owner reach.
// What is found is said of the scope whose sessions read the file, and costs that
// one's budget, so that no repository can use up another's or make up findings
// for it.
func (e *evaluation) foreignRisks() []Finding {
	ids := []string{""}
	for _, repo := range e.report.Repos {
		ids = append(ids, repo.RepoID)
	}
	var all []Finding
	for _, id := range ids {
		for _, v := range e.report.scopeViews[id].foreign() {
			if e.ctx.Err() != nil {
				return all
			}
			f := *v.file
			f.readable = v.readable
			// The tools are those of this scope's sessions, not the owner's.
			f.Tools = v.tools
			if id != "" {
				f.Name = f.Dir + "/" + f.Name
			}
			f.RepoID = id
			all = append(all, e.riskIn(f)...)
		}
	}
	return all
}

// riskIn lists the findings on one file.
func (e *evaluation) riskIn(f File) []Finding {
	found := &findings{s: e.scope(KindRisk, f.RepoID)}
	e.riskLines(found, f)
	return found.list
}

// riskLines adds the lines of one file that seem to hold a credential.
func (e *evaluation) riskLines(found *findings, f File) {
	text, ok := e.text(found.s, f)
	// Splitting the text and looking for the marks is paid for here; matching a
	// marked line against a pattern is paid for by secretIn.
	if !ok || !found.s.m.spend(riskScanCost*len(text)) {
		return
	}
	for i, line := range strings.Split(text, "\n") {
		if e.ctx.Err() != nil {
			return
		}
		what, told := secretIn(found.s.m, line)
		if !told {
			return
		}
		if what == "" {
			continue
		}
		message := fmt.Sprintf("Line %d of %s looks like it holds %s.", i+1, shownName(f), what)
		if !found.add(KindRisk, f, "line:"+strconv.Itoa(i+1), message) {
			return
		}
	}
}
