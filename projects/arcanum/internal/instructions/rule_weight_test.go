package instructions

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

func userFile(id string, tokens int, tools ...Tool) File {
	return File{ID: id, Tokens: tokens, Tools: tools, userStart: tools, resolved: "/" + id}
}

func TestWeightRule(t *testing.T) {
	repoFile := userFile("repo", 50000)
	repoFile.RepoID, repoFile.start = "app", []Tool{ToolClaude}
	imported := userFile("imported", 9000, ToolClaude)
	imported.RepoID = "app"
	onDemandFile := userFile("lazy", 50000)
	dangling := userFile("gone", 50000, ToolClaude)
	dangling.resolved = ""
	twin := userFile("twin", 5000, ToolClaude)
	twin.resolved = "/a"

	type found struct{ id, file string }
	total := func(tool Tool, file string) found {
		return found{findingID(KindWeight, weightTotalKey, string(tool)), file}
	}
	largest := func(tool Tool, file string) found {
		return found{findingID(KindWeight, weightLargestKey, string(tool), file), file}
	}
	even := func(n, tokens int) []File {
		var files []File
		for i := range n {
			files = append(files, userFile(string(rune('a'+i)), tokens, ToolClaude))
		}
		return files
	}

	tests := []struct {
		name  string
		files []File
		want  []found
	}{
		{name: "no files"},
		{name: "at the budget", files: even(1, DefaultWeightBudgetTokens)},
		{name: "uncounted files", files: []File{repoFile, onDemandFile, dangling}},
		{name: "one file under two names", files: []File{userFile("a", 5000, ToolClaude), twin}},
		{
			name:  "a repository's file that the user imports",
			files: []File{imported},
			want:  []found{total(ToolClaude, "imported"), largest(ToolClaude, "imported")},
		},
		{
			name:  "over, largest above a quarter",
			files: []File{userFile("a", 2000, ToolClaude), userFile("b", 7000, ToolClaude)},
			want:  []found{total(ToolClaude, "b"), largest(ToolClaude, "b")},
		},
		{name: "over, every file a quarter or less", files: even(4, 2500), want: []found{total(ToolClaude, "a")}},
		{
			name:  "each tool apart",
			files: []File{userFile("a", 9000, ToolClaude), userFile("b", 8500, ToolCopilot)},
			want: []found{
				total(ToolClaude, "a"), largest(ToolClaude, "a"),
				total(ToolCopilot, "b"), largest(ToolCopilot, "b"),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []found
			for _, f := range weightRule(Report{Files: tt.files}) {
				got = append(got, found{f.ID, f.FileID})
				if f.Kind != KindWeight || f.RepoID != "" || !strings.HasSuffix(f.Text, ".") {
					t.Errorf("finding = %+v", f)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("findings = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAlwaysLoadedTokens(t *testing.T) {
	linked := userFile("link", 300, ToolClaude)
	linked.resolved = "/a"
	repoFile := userFile("repo", 50000)
	repoFile.RepoID, repoFile.start = "app", []Tool{ToolClaude}
	imported := userFile("imported", 300, ToolClaude)
	imported.RepoID = "app"

	tests := []struct {
		name            string
		files           []File
		claude, copilot int
	}{
		{name: "no files"},
		{name: "a repository file and one not loaded at start", files: []File{repoFile, userFile("lazy", 700)}},
		{name: "a repository's file that the user imports", files: []File{imported}, claude: 300},
		{name: "one file listed and linked", files: []File{userFile("a", 300, ToolClaude), linked}, claude: 300},
		{
			name:    "each tool apart",
			files:   []File{userFile("a", 100, ToolClaude), userFile("b", 20, ToolCopilot), userFile("c", 3, ToolClaude, ToolCopilot)},
			claude:  103,
			copilot: 23,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := map[Tool]int{ToolClaude: tt.claude, ToolCopilot: tt.copilot}
			if got := alwaysLoadedTokens(tt.files); !maps.Equal(got, want) {
				t.Errorf("tokens = %v, want %v", got, want)
			}
		})
	}
}

// A file reached through a link counts once, and the report's total is the one
// the Weight finding names.
func TestReportAlwaysLoadedTokens(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", strings.Repeat("x", (DefaultWeightBudgetTokens+1)*bytesPerToken))
	f.link(".claude/CLAUDE.md", ".claude/rules/again.md")
	report := f.discover()
	want := map[Tool]int{ToolClaude: DefaultWeightBudgetTokens + 1, ToolCopilot: 0}
	if !maps.Equal(report.AlwaysLoadedTokens, want) {
		t.Errorf("tokens = %v, want %v", report.AlwaysLoadedTokens, want)
	}
	findings := weightRule(report)
	if len(findings) == 0 || !strings.Contains(findings[0].Text, grouped(want[ToolClaude])) {
		t.Errorf("findings = %+v", findings)
	}
}

func TestWeightRuleText(t *testing.T) {
	findings := weightRule(Report{Files: []File{userFile("a", 2100, ToolClaude), userFile("b", 7000, ToolClaude)}})
	want := []string{
		"About 9,100 tokens of your instructions start every Claude session, over the budget of 8,000.",
		"This file is about 7,000 of the 9,100 tokens of your instructions that start every Claude session.",
	}
	var got []string
	for _, f := range findings {
		got = append(got, f.Text)
	}
	if !slices.Equal(got, want) {
		t.Errorf("texts = %q", got)
	}
}

func TestWeightRuleOnDiscoveredFiles(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", strings.Repeat("x", (DefaultWeightBudgetTokens+1)*bytesPerToken))
	if got := weightRule(f.discover()); len(got) != 2 {
		t.Errorf("findings = %+v", got)
	}
}

func TestGrouped(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 123456: "123,456", 1234567: "1,234,567"} {
		if got := grouped(n); got != want {
			t.Errorf("grouped(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestWeightRuleUsesTheReportsBudget(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", strings.Repeat("x", 1500*bytesPerToken))
	for _, test := range []struct {
		name            string
		budget, want    int
		findsOverweight bool
	}{
		{name: "unset", budget: 0, want: DefaultWeightBudgetTokens},
		{name: "lower", budget: 1000, want: 1000, findsOverweight: true},
		{name: "higher", budget: 2000, want: 2000},
	} {
		t.Run(test.name, func(t *testing.T) {
			opts := Options{Home: f.home, Now: func() time.Time { return testNow }}
			opts.WeightBudgetTokens = test.budget
			report := Build(t.Context(), opts)
			if report.WeightBudgetTokens != test.want {
				t.Errorf("report budget = %d, want %d", report.WeightBudgetTokens, test.want)
			}
			found := weightRule(report)
			if (len(found) > 0) != test.findsOverweight {
				t.Fatalf("findings = %+v", found)
			}
			if test.findsOverweight && !strings.Contains(found[0].Text, "over the budget of 1,000") {
				t.Errorf("text = %q", found[0].Text)
			}
		})
	}
}
