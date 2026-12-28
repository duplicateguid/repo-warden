package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
)

// TestSyncSaysThatChangesAreInAStash syncs a repository in which the user changed
// the line that its remote changes too.
func TestSyncSaysThatChangesAreInAStash(t *testing.T) {
	repo, tree := prunableRepo(t)
	origin := filepath.Join(filepath.Dir(repo), "origin.git")
	theirs := filepath.Join(filepath.Dir(repo), "theirs")
	inGit := func(dir string, args ...string) string {
		t.Helper()
		args = append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	push := func(content string) {
		writeSyncFile(t, theirs, content)
		inGit(theirs, "add", ".")
		inGit(theirs, "commit", "-q", "-m", content)
		inGit(theirs, "push", "-q", "origin", "main")
	}
	inGit(filepath.Dir(repo), "clone", "-q", origin, theirs)
	push("first")
	inGit(repo, "pull", "-q", "--ff-only")

	tests := []struct {
		name string
		sync func() (ok bool)
		want string
	}{
		{name: "one", want: "⚠ fast-forwarded main", sync: func() bool {
			ok, err := syncOneRepo(t.Context(), repo, "app", false)
			if err != nil {
				t.Error(err)
			}
			return ok
		}},
		{name: "all", want: "with uncommitted changes left in a stash", sync: func() bool {
			synced, _ := syncAllRepos(t.Context(), []string{repo}, false)
			return len(synced) > 0
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// What an earlier case left, in the file and in the index.
			inGit(repo, "add", ".")
			inGit(repo, "commit", "-q", "--allow-empty", "-m", "resolved")
			inGit(repo, "push", "-q", "origin", "main")
			inGit(theirs, "pull", "-q", "--ff-only")
			push("upstream " + tt.name)
			writeSyncFile(t, repo, "mine")

			ok := true
			out := captureStdout(t, func() { ok = tt.sync() })

			sha := inGit(repo, "rev-parse", "refs/stash")
			if ok || !strings.Contains(out, tt.want) || !strings.Contains(out, "git stash apply "+sha) {
				t.Errorf("ok = %v, output = %q, want stash %s", ok, out, sha)
			}
		})
	}
	if !listed(t, repo, tree) {
		t.Error("the worktree was pruned")
	}
	if syncSucceeded(&git.SyncResult{Status: git.SyncStatusFailed}) || !syncSucceeded(&git.SyncResult{Status: git.SyncStatusSkipped}) {
		t.Error("a failed sync succeeded, or a skipped one did not")
	}
}

func writeSyncFile(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte(content+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}
