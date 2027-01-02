package instructions

import (
	"context"
	"fmt"
	"testing"
)

const wrongToolRepo = "app"

// countingCtx reports done once its Err has been asked for budget times, so a
// run can be stopped part-way without a clock.
type countingCtx struct {
	context.Context
	budget int
}

func (c *countingCtx) Err() error {
	if c.budget <= 0 {
		return context.Canceled
	}
	c.budget--
	return nil
}

func TestWrongToolRule(t *testing.T) {
	files := []File{
		{ID: "claude", Tools: []Tool{ToolClaude}},
		{ID: "shared", Tools: []Tool{ToolClaude, ToolCopilot}},
		{ID: "copilot", Tools: []Tool{ToolCopilot}},
		{ID: "other", Tools: []Tool{ToolCopilot}},
		{ID: "review", Tools: []Tool{ToolCopilot}, reviewOnly: true},
	}
	tests := []struct {
		name string
		repo Repo
		want string
	}{
		{name: "no files", repo: Repo{Sessions30d: 3}},
		{name: "no sessions", repo: Repo{FileIDs: []string{"copilot"}}},
		{name: "partial", repo: Repo{Sessions30d: 3, Partial: true, FileIDs: []string{"copilot"}}},
		{name: "claude only", repo: Repo{Sessions30d: 3, FileIDs: []string{"claude"}}},
		{name: "both read one", repo: Repo{Sessions30d: 3, FileIDs: []string{"copilot", "shared"}}},
		{name: "code review only", repo: Repo{Sessions30d: 3, FileIDs: []string{"review"}}},
		{
			name: "one for copilot and one for code review",
			repo: Repo{Sessions30d: 1, FileIDs: []string{"review", "copilot"}},
			want: "Only Copilot reads the 1 instruction file here, but 1 Claude session ran in the last 30 days.",
		},
		{
			name: "one file for copilot",
			repo: Repo{Sessions30d: 1, FileIDs: []string{"copilot"}},
			want: "Only Copilot reads the 1 instruction file here, but 1 Claude session ran in the last 30 days.",
		},
		{
			name: "two files for copilot",
			repo: Repo{Sessions30d: 4, FileIDs: []string{"copilot", "other"}},
			want: "Only Copilot reads the 2 instruction files here, but 4 Claude sessions ran in the last 30 days.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.repo.RepoID = wrongToolRepo
			findings := wrongToolFindings(t.Context(), Report{Files: files, Repos: []Repo{tt.repo}}, newFileIndex(files))
			if tt.want == "" {
				if len(findings) != 0 {
					t.Fatalf("findings = %+v", findings)
				}
				return
			}
			if len(findings) != 1 {
				t.Fatalf("findings = %+v", findings)
			}
			want := Finding{ID: findingID(KindWrongTool, wrongToolRepo), Kind: KindWrongTool, RepoID: wrongToolRepo, Text: tt.want, Tool: ToolClaude}
			if findings[0] != want {
				t.Errorf("finding = %+v, want %+v", findings[0], want)
			}
		})
	}
}

// copilotFiles returns n files that only Copilot reads, and their IDs.
func copilotFiles(n int) ([]File, []string) {
	files := make([]File, 0, n)
	ids := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("f%d", i)
		ids = append(ids, id)
		files = append(files, File{ID: id, Tools: []Tool{ToolCopilot}})
	}
	return files, ids
}

// TestWrongToolLookupsAreLinear counts the reads of the file index. Each
// repository without a Claude file reads each of its IDs once, so the reads
// grow with the files and repositories, not with their square.
func TestWrongToolLookupsAreLinear(t *testing.T) {
	tests := []struct {
		name  string
		files int
		repos int
	}{
		{name: "ten files, one repo", files: 10, repos: 1},
		{name: "twenty files, one repo", files: 20, repos: 1},
		{name: "forty files, one repo", files: 40, repos: 1},
		{name: "forty files, three repos", files: 40, repos: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files, ids := copilotFiles(tt.files)
			repos := make([]Repo, 0, tt.repos)
			for i := 0; i < tt.repos; i++ {
				repos = append(repos, Repo{RepoID: fmt.Sprintf("r%d", i), Sessions30d: 1, FileIDs: ids})
			}
			ix := newFileIndex(files)
			findings := wrongToolFindings(t.Context(), Report{Files: files, Repos: repos}, ix)
			if len(findings) != tt.repos {
				t.Errorf("findings = %d, want %d", len(findings), tt.repos)
			}
			if want := tt.files * tt.repos; ix.lookups != want {
				t.Errorf("lookups = %d, want %d", ix.lookups, want)
			}
		})
	}
}

func TestWrongToolLookupStopsAtClaudeFile(t *testing.T) {
	files := []File{{ID: "claude", Tools: []Tool{ToolClaude}}, {ID: "copilot", Tools: []Tool{ToolCopilot}}}
	ix := newFileIndex(files)
	repo := Repo{RepoID: wrongToolRepo, Sessions30d: 1, FileIDs: []string{"claude", "copilot"}}
	if got := wrongToolFindings(t.Context(), Report{Files: files, Repos: []Repo{repo}}, ix); len(got) != 0 {
		t.Errorf("findings = %+v", got)
	}
	if ix.lookups != 1 {
		t.Errorf("lookups = %d, want 1: the first Claude file ends the search", ix.lookups)
	}
}

func TestWrongToolFindingsStopWhenCancelled(t *testing.T) {
	files, ids := copilotFiles(2)
	repos := []Repo{
		{RepoID: "a", Sessions30d: 1, FileIDs: ids},
		{RepoID: "b", Sessions30d: 1, FileIDs: ids},
		{RepoID: "c", Sessions30d: 1, FileIDs: ids},
	}
	t.Run("cancelled before the rule", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		ix := newFileIndex(files)
		if got := wrongToolFindings(ctx, Report{Files: files, Repos: repos}, ix); len(got) != 0 || ix.lookups != 0 {
			t.Errorf("findings = %+v, lookups = %d; want none", got, ix.lookups)
		}
	})
	t.Run("cancelled after the first repository", func(t *testing.T) {
		ctx := &countingCtx{Context: t.Context(), budget: 1}
		got := wrongToolFindings(ctx, Report{Files: files, Repos: repos}, newFileIndex(files))
		if len(got) != 1 || got[0].RepoID != "a" {
			t.Errorf("findings = %+v, want only repository a", got)
		}
	})
}

func TestWrongToolBuildMarksUnfinishedPartial(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.github/copilot-instructions.md", "rules")
	f.write(".claude/projects/"+projectSlug(f.repo)+"/s.jsonl", "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	report := Build(ctx, Options{Home: f.home, Repos: []RepoInput{{ID: wrongToolRepo, Path: f.repo}}})
	if len(report.Repos) != 1 || !report.Repos[0].Partial {
		t.Fatalf("repos = %+v, want one partial repository", report.Repos)
	}
	for _, finding := range report.Findings {
		if finding.Kind == KindWrongTool {
			t.Errorf("finding = %+v, want none for a repository left unfinished", finding)
		}
	}
}

func TestWrongToolRuleOnDiscoveredRepo(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.github/copilot-instructions.md", "rules")
	f.write(".claude/projects/"+projectSlug(f.repo)+"/s.jsonl", "")
	report := Discover(t.Context(), Options{Home: f.home, Repos: []RepoInput{{ID: wrongToolRepo, Path: f.repo}}})
	if got := wrongToolRule(newEvaluation(t.Context(), report, ruleBudget)); len(got) != 1 {
		t.Errorf("findings = %+v", got)
	}
}

// TestWrongToolRuleHonoursEvaluationCtx runs the rule as rules() wires it, from
// an evaluation: a done context stops it before the next repository.
func TestWrongToolRuleHonoursEvaluationCtx(t *testing.T) {
	files, ids := copilotFiles(1)
	repos := []Repo{
		{RepoID: "a", Sessions30d: 1, FileIDs: ids},
		{RepoID: "b", Sessions30d: 1, FileIDs: ids},
	}
	report := Report{Files: files, Repos: repos}
	tests := []struct {
		name   string
		budget int
		want   int
	}{
		{name: "not done", budget: 2, want: 2},
		{name: "done after the first repository", budget: 1, want: 1},
		{name: "done before the first repository", budget: 0, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEvaluation(&countingCtx{Context: t.Context(), budget: tt.budget}, report, ruleBudget)
			if got := wrongToolRule(e); len(got) != tt.want {
				t.Errorf("findings = %+v, want %d", got, tt.want)
			}
		})
	}
}

// TestRulesWireWrongToolRule checks the rule list holds this rule, so that a
// done context stops it in an evaluation run.
func TestRulesWireWrongToolRule(t *testing.T) {
	files, ids := copilotFiles(1)
	report := Report{Files: files, Repos: []Repo{{RepoID: "a", Sessions30d: 1, FileIDs: ids}}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, find := range rules() {
		if got := find(newEvaluation(ctx, report, ruleBudget)); len(got) != 0 {
			t.Errorf("rule found %+v with a done context", got)
		}
	}
}
