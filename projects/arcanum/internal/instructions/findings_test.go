package instructions

import (
	"slices"
	"strings"
	"testing"
)

func TestDriftFindings(t *testing.T) {
	const (
		claude  = "code/app/CLAUDE.md"
		agents  = "code/app/AGENTS.md"
		copilot = "code/app/.github/copilot-instructions.md"
	)
	two := "CLAUDE.md and AGENTS.md differ and neither imports the other."
	runRuleCases(t, KindDrift, []ruleCase{
		{name: "one file", files: map[string]string{claude: "a"}},
		{name: "same text", files: map[string]string{claude: "a\r\n", agents: "a"}},
		{name: "differs", files: map[string]string{claude: "a", agents: "b"}, want: []string{two}},
		{name: "imports", files: map[string]string{claude: "@AGENTS.md\nmore", agents: "b", copilot: "c"}},
		{name: "imports through another file", files: map[string]string{claude: "@docs/x.md", "code/app/docs/x.md": "@../AGENTS.md", agents: "b"}},
		{
			name:  "imports something else",
			files: map[string]string{claude: "@docs/x.md", "code/app/docs/x.md": "x", agents: "b"},
			want:  []string{two},
		},
		{name: "link", files: map[string]string{agents: "b"}, links: map[string]string{claude: "AGENTS.md"}},
		{
			name:  "three",
			files: map[string]string{claude: "a", agents: "a", copilot: "c"},
			want:  []string{"CLAUDE.md, AGENTS.md and .github/copilot-instructions.md differ and none imports another."},
		},
	})
}

func TestRiskFindings(t *testing.T) {
	// The values are assembled so that no scanner takes this file for a leak.
	body := strings.Repeat("a1B2", 10)
	tests := []struct {
		name, line, what string
	}{
		{"aws", "key: AKIA" + strings.Repeat("Q7", 8), "an AWS access key"},
		{"github", "export T=ghp_" + body, "a GitHub token"},
		{"gitlab", "glpat-" + body, "a GitLab token"},
		{"anthropic", "`sk-ant-" + body + "`", "an Anthropic API key"},
		{"openai", "sk-proj-" + body, "an API key"},
		{"slack", "xoxb-" + body, "a Slack token"},
		{"google", "AIza" + body[:35], "a Google API key"},
		{"npm", "npm_" + body[:36], "an npm token"},
		{"private key", "-----BEGIN RSA PRIVATE KEY-----", "a private key"},
		{"placeholder", "ghp_" + strings.Repeat("x", 36), ""},
		{"inside a word", "task-" + body, ""},
		{"words only", "sk-" + strings.Repeat("word-", 8), ""},
		{"plain", "use a token from the keyring", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/CLAUDE.md", "intro\n"+tc.line+"\n")
			got := findingTexts(f.discover(), KindRisk)
			want := []string{}
			if tc.what != "" {
				want = []string{"Line 2 of CLAUDE.md looks like it holds " + tc.what + "."}
			}
			if !slices.Equal(got, want) {
				t.Errorf("findings = %q, want %q", got, want)
			}
		})
	}
}

func TestEvaluateIsStable(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "@a.md @b.md")
	f.write("code/app/AGENTS.md", "other")
	evaluate := func() []Finding {
		report := f.discover()
		report.Repos = append(report.Repos, Repo{RepoID: "bare"})
		return Evaluate(t.Context(), report)
	}
	first, second := evaluate(), evaluate()
	if !slices.Equal(first, second) {
		t.Fatalf("findings = %v then %v", first, second)
	}
	var kinds []Kind
	ids := map[string]bool{}
	for _, finding := range first {
		kinds = append(kinds, finding.Kind)
		ids[finding.ID] = true
	}
	want := []Kind{KindMissing, KindBroken, KindBroken, KindDrift}
	if !slices.Equal(kinds, want) {
		t.Errorf("kinds = %v, want %v", kinds, want)
	}
	if len(ids) != len(first) {
		t.Errorf("IDs repeat: %v", first)
	}
}

func TestEvaluateEmptyAndUnreadable(t *testing.T) {
	if got := Evaluate(t.Context(), Report{}); got == nil || len(got) != 0 {
		t.Errorf("Evaluate = %v, want an empty list", got)
	}
	e := newEvaluation(t.Context(), Report{}, ruleBudget)
	scope := e.scope(KindRisk, "")
	if _, ok := e.text(scope, File{}); ok {
		t.Error("an unreadable file has no text")
	}
	if _, ok := e.text(scope, File{readable: true}); ok {
		t.Error("a file that fails to read has no text")
	}
}
