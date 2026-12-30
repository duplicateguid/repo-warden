package security

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const gitCannotRun = "fatal: unable to read the object database"

// failCheckoutCheckOnce puts a stand-in for git first on PATH, whose first
// check of a worktree's checkout fails as body says. Every other command, and
// every later check, is git's own.
func failCheckoutCheckOnce(t *testing.T, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a POSIX sh script")
	}
	real, err := exec.LookPath(gitBinary)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	failed := filepath.Join(t.TempDir(), "failed")
	writeScript(t, filepath.Join(bin, gitBinary), "#!/bin/sh\n"+
		"if [ \"$1 $2\" = 'rev-parse --show-toplevel' ] && [ ! -e "+shellQuote(failed)+" ]; then\n"+
		": > "+shellQuote(failed)+"\n"+body+"\nfi\n"+
		"exec "+shellQuote(real)+" \"$@\"\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func failWith(message string) string {
	return "echo " + shellQuote(message) + " >&2\nexit 128"
}

// A git that fails did not say that the worktree is somebody else's. A resume
// that took it for that would start over, and the next check would let it remove
// the worktree with what the agent did not commit.
func TestResumeWithAGitThatFailsOnce(t *testing.T) {
	f := newTestFixer(t)
	repo, worktree := failedFix(t, f)
	failCheckoutCheckOnce(t, failWith(gitCannotRun))

	f.ResumeFixAsync(testResumeRepoID, repo, "main", nil)
	awaitEnded(t, f)

	requireResumable(t, f, worktree)
}

// The removal leaves the worktree alone on such a failure, and does not call it
// foreign, on which the workflow would forget it.
func TestRemoveFixWorktreeWithAGitThatFailsOnce(t *testing.T) {
	repo := newRepo(t, "repo")
	path := repo + "-security-fix"
	addWorktree(testFixBranch)(t, repo, path)
	keep := writeKeepFile(t, path)
	failCheckoutCheckOnce(t, failWith(gitCannotRun))

	err := removeFixWorktree(context.Background(), repo, path)

	if err == nil || errors.Is(err, errForeignWorktree) {
		t.Errorf("removeFixWorktree() = %v, want git's failure", err)
	}
	if !exists(keep) {
		t.Error("the worktree was removed")
	}
}

// Only git's answer that there is no repository says that a directory is not a
// checkout of a fix.
func TestHasFixCheckoutOfAGitThatFails(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "not a repository", body: failWith(notARepository + " (or any of the parent directories): .git")},
		{name: "git's directory is gone", body: failWith(notARepository + ": /gone/.git/worktrees/fix")},
		{name: "translated unless asked not to be", body: "[ \"$LC_ALL\" = C ] || " +
			"{ echo 'fatal: kein Git-Repository' >&2; exit 128; }\n" + failWith(notARepository)},
		{name: "another fatal error", body: failWith(gitCannotRun), wantErr: true},
		{name: "a repository of another user", body: failWith("fatal: detected dubious ownership in repository"), wantErr: true},
		{name: "a git that says nothing", body: "exit 1", wantErr: true},
		{name: "a git that is killed", body: "kill -9 $$", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LC_ALL", "de_DE.UTF-8")
			dir := t.TempDir()
			info, err := os.Lstat(dir)
			if err != nil {
				t.Fatal(err)
			}
			failCheckoutCheckOnce(t, tc.body)

			owned, err := hasFixCheckout(context.Background(), dir, info)

			if owned || (err != nil) != tc.wantErr {
				t.Errorf("hasFixCheckout() = %v, %v; want false, error = %v", owned, err, tc.wantErr)
			}
		})
	}
}

// A file that took a worktree's place is somebody else's, though git can not be
// run there to say so.
func TestRemoveFixWorktreeReplacedByAFile(t *testing.T) {
	repo := newRepo(t, "repo")
	path := repo + "-security-fix"
	addWorktree(testFixBranch)(t, repo, path)
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := removeFixWorktree(context.Background(), repo, path)

	if !errors.Is(err, errForeignWorktree) {
		t.Errorf("removeFixWorktree() = %v, want errForeignWorktree", err)
	}
	if !exists(path) {
		t.Error("the file was removed")
	}
}
