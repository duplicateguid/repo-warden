package instructions

import (
	"slices"
	"testing"
)

func TestMissingRule(t *testing.T) {
	tests := []struct {
		name  string
		repos []Repo
		want  []string
		texts []string
	}{
		{name: "no repositories"},
		{name: "a repository with a file", repos: []Repo{{RepoID: "a", FileIDs: []string{"f"}}}},
		{
			name: "ranked by sessions, then automation, then id",
			repos: []Repo{
				{RepoID: "quiet-b"},
				{RepoID: "quiet-auto", automation: true},
				{RepoID: "busy", Sessions30d: 5},
				{RepoID: "once", Sessions30d: 1, automation: true},
				{RepoID: "quiet-a"},
			},
			want: []string{"busy", "once", "quiet-auto", "quiet-a", "quiet-b"},
			texts: []string{
				"No instruction file for any tool, with 5 Claude sessions in the last 30 days.",
				"No instruction file for any tool, with 1 Claude session in the last 30 days and a Taskfile, Makefile or CI workflow.",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			findings := missingRule(Report{Repos: tt.repos})
			var got []string
			for _, f := range findings {
				got = append(got, f.RepoID)
				if f.Kind != KindMissing || f.FileID != "" || f.ID == "" {
					t.Errorf("finding = %+v", f)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("repos = %v, want %v", got, tt.want)
			}
			for i, text := range tt.texts {
				if findings[i].Text != text {
					t.Errorf("text = %q, want %q", findings[i].Text, text)
				}
			}
		})
	}
}

func TestFindingID(t *testing.T) {
	id := findingID(KindMissing, "a")
	if len(id) != idLength || id != findingID(KindMissing, "a") {
		t.Errorf("id = %q is not stable", id)
	}
	for _, other := range []string{
		findingID(KindMissing, "b"),
		findingID(KindWrongTool, "a"),
		findingID(KindMissing, "a", ""),
	} {
		if other == id {
			t.Errorf("id %q is shared", id)
		}
	}
}
