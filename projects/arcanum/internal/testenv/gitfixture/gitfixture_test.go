package gitfixture_test

import (
	"context"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/testenv"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

func TestMain(m *testing.M) { testenv.Run(m) }

// The benchmarks do not run in the build, so this keeps the fixture honest.
func TestRepo(t *testing.T) {
	cases := []struct {
		name          string
		worktrees     int
		wantWorktrees int
	}{
		{name: "no linked worktree", worktrees: 0, wantWorktrees: 0},
		{name: "two linked worktrees", worktrees: 2, wantWorktrees: 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			info, err := git.GetRepoInfo(context.Background(), gitfixture.Repo(t, tc.worktrees))
			if err != nil {
				t.Fatal(err)
			}
			if info.Branch != "main" || info.Ahead != 2 || info.UncommittedChanges != 3 {
				t.Errorf("branch %q, ahead %d, uncommitted %d", info.Branch, info.Ahead, info.UncommittedChanges)
			}
			if !info.IsGitHub || info.Version != "1.2.3" {
				t.Errorf("isGitHub %v, version %q", info.IsGitHub, info.Version)
			}
			if len(info.Worktrees) != tc.wantWorktrees {
				t.Errorf("worktrees = %d, want %d", len(info.Worktrees), tc.wantWorktrees)
			}
		})
	}
}
