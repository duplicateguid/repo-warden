package instructions

import (
	"strings"
	"testing"
)

func TestDriftFindings(t *testing.T) {
	const (
		claude  = "code/app/CLAUDE.md"
		dotted  = "code/app/.claude/CLAUDE.md"
		agents  = "code/app/AGENTS.md"
		copilot = "code/app/.github/copilot-instructions.md"
	)
	beside := func(name string) []string {
		return []string{name + " is beside AGENTS.md, which should be the only one: move what it holds into AGENTS.md, then remove it."}
	}
	apart := func(names string) []string {
		return []string{names + " are separate files to keep in step: move their text into one AGENTS.md, then remove them."}
	}
	runRuleCases(t, KindDrift, []ruleCase{
		{name: "only AGENTS.md", files: map[string]string{agents: "a"}},
		{name: "only a Claude file", files: map[string]string{claude: "a"}},
		{name: "only the Copilot file", files: map[string]string{copilot: "a"}},
		{name: "two Claude files", files: map[string]string{claude: "a", dotted: "b"}},
		{name: "same text", files: map[string]string{claude: "a", agents: "a"}, want: beside("CLAUDE.md")},
		{name: ".claude", files: map[string]string{dotted: "a", agents: "b"}, want: beside(".claude/CLAUDE.md")},
		{name: "Copilot", files: map[string]string{copilot: "a", agents: "b"}, want: beside(".github/copilot-instructions.md")},
		{name: "import and more", files: map[string]string{claude: "@AGENTS.md\nmore", agents: "b"}, want: beside("CLAUDE.md")},
		{
			name:  "all",
			files: map[string]string{claude: "a", dotted: "b", agents: "c", copilot: "d"},
			want:  []string{"CLAUDE.md, .claude/CLAUDE.md and .github/copilot-instructions.md are beside AGENTS.md, which should be the only one: move what they hold into AGENTS.md, then remove them."},
		},
		{name: "Claude and Copilot", files: map[string]string{claude: "a", copilot: "a"}, want: apart("CLAUDE.md and .github/copilot-instructions.md")},
		{name: ".claude and Copilot", files: map[string]string{dotted: "a", copilot: "b"}, want: apart(".claude/CLAUDE.md and .github/copilot-instructions.md")},
		{
			name:  "one importing the other",
			files: map[string]string{claude: "@.github/copilot-instructions.md", copilot: "b"},
			want:  apart("CLAUDE.md and .github/copilot-instructions.md"),
		},
		{name: "one a link to the other", files: map[string]string{copilot: "a"}, links: map[string]string{claude: ".github/copilot-instructions.md"}},
		{name: "a pointer and Copilot without AGENTS.md", files: map[string]string{claude: "@AGENTS.md", copilot: "b"}},
		{name: "import only", files: map[string]string{claude: "@AGENTS.md\n", agents: "b"}},
		{name: "pointers from below", files: map[string]string{dotted: "@../AGENTS.md", copilot: "[shared](../AGENTS.md)", agents: "b"}},
		{name: "linked to AGENTS.md", files: map[string]string{agents: "b"}, links: map[string]string{claude: "AGENTS.md"}},
		{name: "plain sentence", files: map[string]string{claude: "See AGENTS.md.", agents: "b"}, want: beside("CLAUDE.md")},
		{name: "a file elsewhere", files: map[string]string{claude: "@docs/AGENTS.md", "code/app/docs/AGENTS.md": "d", agents: "b"}, want: beside("CLAUDE.md")},
		{name: "not imported from .claude", files: map[string]string{dotted: "@AGENTS.md", agents: "b"}, want: beside(".claude/CLAUDE.md")},
		{name: "local and nested", files: map[string]string{
			agents: "b", "code/app/CLAUDE.local.md": "l", "code/app/sub/CLAUDE.md": "s",
			"code/app/.claude/rules/r.md": "r", "code/app/.github/instructions/g.instructions.md": "g",
		}},
		{name: "a link to nothing for AGENTS.md", files: map[string]string{claude: "a"}, links: map[string]string{agents: "gone.md"}},
	})
}

// TestDriftReadsNoPointerInAFileThatGrew: a file over the limit of what is read
// by the time the rule reads it may hold anything after its pointer.
func TestDriftReadsNoPointerInAFileThatGrew(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "@AGENTS.md")
	f.write("code/app/AGENTS.md", "a")
	report := f.discover()
	if got := findingTexts(report, KindDrift); len(got) != 0 {
		t.Fatalf("findings %q", got)
	}
	f.write("code/app/CLAUDE.md", "@AGENTS.md\n<!--"+strings.Repeat("c", MaxReadBytes)+"-->")
	if got := findingTexts(report, KindDrift); len(got) != 1 {
		t.Errorf("findings %q", got)
	}
}

func TestOnlyPointsToAgents(t *testing.T) {
	// The text of this repository's own .github/copilot-instructions.md.
	const ownCopilot = "# Copilot Instructions\n\n" +
		"Read [AGENTS.md](../AGENTS.md) at the repository root before you plan or change anything. " +
		"It holds all the instructions for this repository: commands, code map, invariants, testing, " +
		"decision records and versioning. Add new instructions there, not here.\n"
	// golem's pointer, which wraps over two lines, and archify's.
	const wrapped = "# Golem\n\nRead [AGENTS.md](AGENTS.md) before you plan or change anything. It holds all\n" +
		"the instructions for this repository; add new ones there, not here.\n"
	// The size that the rule is stated with.
	const limit = 400
	// A link that is n bytes long.
	link := func(n int) string {
		return "[" + strings.Repeat("a", n-len("[](AGENTS.md)")) + "](AGENTS.md)"
	}
	cases := []struct {
		name, text string
		want       bool
	}{
		{"prose around an import", "Read @AGENTS.md.", true},
		{"prose around a link", "Read [AGENTS.md](AGENTS.md) first.", true},
		{"a link after another", "[a](OTHER.md) and [b](AGENTS.md)", true},
		{"a code label", "See [`AGENTS.md`](AGENTS.md).", true},
		{"a list item", "- @AGENTS.md", true},
		{"a link in a code span", "Write `[a](AGENTS.md)` here", false},
		{"an import in a code span", "Write ``@AGENTS.md`` here", false},
		{"a link to another file", "Read [the rules](docs/AGENTS.md) first.", false},
		{"an address", "mail me@AGENTS.md", false},
		{"a paragraph over two lines", wrapped, true},
		{"a link in the second line", "All the rules are\nin [a](AGENTS.md).", true},
		{"two paragraphs that lead there", "See [a](AGENTS.md).\n\nRead @AGENTS.md first.", true},
		{"a paragraph of its own text", "Read [a](AGENTS.md).\n\nUse tabs.", false},
		{"its own text first", "Use tabs.\n\nRead [a](AGENTS.md).", false},
		{"a list item of its own text", "Read [a](AGENTS.md):\n- use tabs", false},
		{"text before an import", "Use tabs.\n@AGENTS.md", false},
		{"import", "@AGENTS.md", true},
		{"relative", "@./AGENTS.md", true},
		{"link", "[AGENTS.md](AGENTS.md)", true},
		{"link to a heading", "[rules](./AGENTS.md#rules)", true},
		{"headings, blanks and comments", "\ufeff# Title\n\n<!-- a\n\nnote -->\n  @AGENTS.md  \n\n## More\n", true},
		{"the largest file", link(limit), true},
		{"a file too large", link(limit + 1), false},
		{"too large for its comment", "@AGENTS.md\n<!--" + strings.Repeat("a", limit) + "-->", false},
		{"empty", "", false},
		{"headings only", "# AGENTS.md\n", false},
		{"commented out", "<!-- @AGENTS.md -->", false},
		{"sentence", "Read AGENTS.md", false},
		{"bare name", "AGENTS.md", false},
		{"text after an import", "@AGENTS.md\nUse tabs.", false},
		{"twice", "@AGENTS.md\n@AGENTS.md", true},
		{"code", "    @AGENTS.md", false},
		{"fenced", "```\n@AGENTS.md\n```", false},
		{"absolute", "@/AGENTS.md", false},
		{"other file", "@OTHER.md", false},
		{"unclosed comment", "@AGENTS.md\n<!--", false},
	}
	for _, tc := range cases {
		if got := onlyPointsToAgents(".", tc.text); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
	if !onlyPointsToAgents(githubDirName, ownCopilot) {
		t.Error("this repository's Copilot file is not taken for a pointer")
	}
	if onlyPointsToAgents(".", ownCopilot) {
		t.Error("../AGENTS.md from the root is not the root AGENTS.md")
	}
}

// TestDriftIsNotSaidOutOfBudget: whichever unit is the last, a finding is not
// made of files that were read in part.
func TestDriftIsNotSaidOutOfBudget(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "one")
	f.write("code/app/AGENTS.md", "two")
	report := f.discover()
	for budget := range 1 << 16 {
		e := newEvaluation(t.Context(), report, flat(budget))
		e.clock = tickingClock(0)
		found := driftFindings(e)
		over := e.use(KindDrift, "app").m.over()
		if over == (len(found) != 0) {
			t.Fatalf("budget %d: over %v, findings %v", budget, over, found)
		}
		if !over {
			return
		}
	}
	t.Fatal("no budget was enough")
}
