package instructions

import "testing"

func TestWrongToolRule(t *testing.T) {
	files := []File{
		{ID: "claude", Tools: []Tool{ToolClaude}},
		{ID: "shared", Tools: []Tool{ToolClaude, ToolCopilot}},
		{ID: "copilot", Tools: []Tool{ToolCopilot}},
		{ID: "other", Tools: []Tool{ToolCopilot}},
	}
	tests := []struct {
		name string
		repo Repo
		want string
	}{
		{name: "no files", repo: Repo{Sessions30d: 3}},
		{name: "no sessions", repo: Repo{FileIDs: []string{"copilot"}}},
		{name: "claude only", repo: Repo{Sessions30d: 3, FileIDs: []string{"claude"}}},
		{name: "both read one", repo: Repo{Sessions30d: 3, FileIDs: []string{"copilot", "shared"}}},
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
			tt.repo.RepoID = "app"
			findings := wrongToolRule(Report{Files: files, Repos: []Repo{tt.repo}})
			if tt.want == "" {
				if len(findings) != 0 {
					t.Fatalf("findings = %+v", findings)
				}
				return
			}
			if len(findings) != 1 {
				t.Fatalf("findings = %+v", findings)
			}
			want := Finding{ID: findingID(KindWrongTool, "app"), Kind: KindWrongTool, RepoID: "app", Text: tt.want}
			if findings[0] != want {
				t.Errorf("finding = %+v, want %+v", findings[0], want)
			}
		})
	}
}

func TestWrongToolRuleOnDiscoveredRepo(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.github/copilot-instructions.md", "rules")
	f.write(".claude/projects/"+projectSlug(f.repo)+"/s.jsonl", "")
	report := Discover(t.Context(), Options{Home: f.home, Repos: []RepoInput{{ID: "app", Path: f.repo}}})
	if got := wrongToolRule(report); len(got) != 1 {
		t.Errorf("findings = %+v", got)
	}
}
