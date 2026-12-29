package cmd

import (
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/syncstate"
)

func TestPrintBlockedSync(t *testing.T) {
	tests := []struct {
		name  string
		block *git.SyncBlock
		want  []string
	}{
		{name: "without a block", want: []string{"blocked: why"}},
		{
			name:  "all files listed",
			block: git.NewSyncBlock(git.SyncBlockUncommitted, "work", "why", []string{"a.go", "b.go"}),
			want:  []string{"blocked: why", "a.go", "b.go"},
		},
		{
			name:  "files left out",
			block: &git.SyncBlock{Files: []string{"a.go"}, FileCount: 4},
			want:  []string{"a.go", "and 3 more"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &git.SyncResult{Status: git.SyncStatusBlocked, Detail: "why", Blocked: tt.block}
			out := captureStdout(t, func() { printSyncResult(result) })
			for _, want := range tt.want {
				if !strings.Contains(out, want) {
					t.Errorf("output = %q, want %q", out, want)
				}
			}
			if syncSucceeded(result) {
				t.Error("a blocked sync succeeded")
			}
		})
	}
}

func TestSyncSummaryCountsBlocked(t *testing.T) {
	tests := []struct {
		name    string
		blocked int
		want    bool
	}{
		{name: "none"},
		{name: "two", blocked: 2, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := syncSummary(map[string]int{git.SyncStatusBlocked: tt.blocked})
			if strings.Contains(got, "blocked") != tt.want {
				t.Errorf("syncSummary() = %q", got)
			}
		})
	}
}

// TestSyncClearsTheRecord checks that a successful arc sync deletes what the
// daemon shows.
func TestSyncClearsTheRecord(t *testing.T) {
	for _, all := range []bool{false, true} {
		name := "one"
		if all {
			name = "all"
		}
		t.Run(name, func(t *testing.T) {
			repo := makeRepoDir(t, "sync-repo")
			runner := newGitStubRunner()
			seedRepoInfo(runner, repo, "main", "", "https://github.com/example/sync-repo.git")
			seedSyncSuccess(runner, repo)
			installGitStub(t, runner)
			states, id := syncstate.NewStore(), git.PathToID(repo)
			states.Record(id, &git.SyncResult{Status: git.SyncStatusBlocked, Blocked: git.NewSyncBlock(git.SyncBlockUncommitted, "main", "why", nil)})
			if states.Get(id) == nil {
				t.Fatal("no record to clear")
			}

			captureStdout(t, func() {
				if all {
					syncAllRepos(t.Context(), []string{repo}, false)
				} else if ok, err := syncOneRepo(t.Context(), repo, "sync-repo", false); err != nil || !ok {
					t.Errorf("syncOneRepo() = %v, %v", ok, err)
				}
			})

			if got := states.Get(id); got != nil {
				t.Errorf("record = %+v, want it gone", got)
			}
		})
	}
}

// TestScanDeletesTheRecordOfARemovedRepository checks that a repository which a
// scan takes out of the list leaves no record behind.
func TestScanDeletesTheRecordOfARemovedRepository(t *testing.T) {
	root := t.TempDir()
	gone := filepath.Join(root, "gone")
	writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: gone}}})
	states, id := syncstate.NewStore(), git.PathToID(gone)
	states.Record(id, &git.SyncResult{Status: git.SyncStatusBlocked, Blocked: git.NewSyncBlock(git.SyncBlockUncommitted, "main", "why", nil)})

	cmd := scanCmd()
	cmd.SetArgs([]string{root})
	captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Errorf("scan: %v", err)
		}
	})

	if got := states.Get(id); got != nil {
		t.Errorf("record = %+v, want it gone", got)
	}
}
