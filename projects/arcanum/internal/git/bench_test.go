package git_test

import (
	"context"
	"fmt"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

// Linked worktrees of the fixture repository in each case.
var benchWorktrees = []int{0, 4}

func BenchmarkGetRepoInfo(b *testing.B) {
	for _, worktrees := range benchWorktrees {
		b.Run(fmt.Sprintf("linked=%d", worktrees), func(b *testing.B) {
			repo := gitfixture.Repo(b, worktrees)
			for b.Loop() {
				if _, err := git.GetRepoInfo(context.Background(), repo); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkListWorktrees(b *testing.B) {
	for _, worktrees := range benchWorktrees {
		b.Run(fmt.Sprintf("linked=%d", worktrees), func(b *testing.B) {
			repo := gitfixture.Repo(b, worktrees)
			for b.Loop() {
				if _, err := git.ListWorktrees(context.Background(), repo); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
