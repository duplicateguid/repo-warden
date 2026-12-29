package cmd

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/syncstate"
)

// TestSyncOfAnEditedFile syncs a repository in which the user changed the line
// that its remote changes too.
func TestSyncOfAnEditedFile(t *testing.T) {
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

	push("upstream")
	writeSyncFile(t, repo, "mine")
	states, id := syncstate.NewStore(), git.PathToID(repo)
	one := func(dryRun bool) func() bool {
		return func() bool {
			ok, err := syncOneRepo(t.Context(), repo, "app", dryRun)
			if err != nil {
				t.Error(err)
			}
			return ok
		}
	}
	tests := []struct {
		name string
		sync func() (ok bool)
		want []string
		// before is what the user does first.
		before func()
		wantOK bool
		// wantRecord is whether the dashboard then shows the repository as blocked.
		wantRecord bool
	}{
		{name: "dry run", sync: one(true), want: []string{"would fast-forward main", "would be blocked by uncommitted changes if it changes these files", syncFile}, wantOK: true},
		{name: "one", sync: one(false), want: []string{"blocked: ", syncFile}, wantRecord: true},
		{name: "all", want: []string{"blocked: ", syncFile, "1"}, wantRecord: true, sync: func() bool {
			synced, _ := syncAllRepos(t.Context(), []string{repo}, false)
			return len(synced) > 0
		}},
		{name: "discarded", before: func() { inGit(repo, "checkout", "--", syncFile) }, sync: one(false), want: []string{"fast-forwarded main"}, wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.before != nil {
				tt.before()
			}
			ok := false
			out := captureStdout(t, func() { ok = tt.sync() })

			if ok != tt.wantOK {
				t.Errorf("ok = %v, want %v", ok, tt.wantOK)
			}
			for _, want := range tt.want {
				if !strings.Contains(out, want) {
					t.Errorf("output = %q, want %q", out, want)
				}
			}
			if got := states.Get(id); (got != nil) != tt.wantRecord {
				t.Errorf("record = %+v, want one: %v", got, tt.wantRecord)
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

const syncFile = "file.txt"

func writeSyncFile(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, syncFile), []byte(content+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPrintBlocker(t *testing.T) {
	many := make([]string, git.MaxBlockedFiles+3)
	for i := range many {
		many[i] = "f"
	}
	tests := []struct {
		name  string
		files []string
		err   error
		want  string
	}{
		{name: "none"},
		{name: "not known", err: errors.New("no index"), want: "no index"},
		{name: "many", files: many, want: "and 3 more"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := captureStdout(t, func() { printBlocker("changes", "always", tt.files, tt.err) })
			if (out == "") != (tt.want == "") || !strings.Contains(out, tt.want) {
				t.Errorf("output = %q, want %q", out, tt.want)
			}
		})
	}
}
