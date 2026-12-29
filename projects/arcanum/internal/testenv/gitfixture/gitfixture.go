// Package gitfixture builds the repository that the performance measurements
// read: the benchmarks of package git and the process counts of package server.
// It is for tests only.
package gitfixture

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	// RemoteURL is the origin of the fixture. Nothing is ever fetched from it.
	RemoteURL = "git@github.com:example-org/fixture.git"

	history    = 20
	aheadOf    = 2
	changed    = 3
	gitTimeout = 30 * time.Second

	mainBranch = "main"
	filePerm   = 0o644
)

// identity lets git commit where the home directory holds no configuration.
var identity = []string{
	"GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.com",
	"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.com",
}

// Repo builds a repository under a directory of tb and returns its path. It has
// a GitHub origin, a version.yaml, commits ahead of its upstream, uncommitted
// files and the given number of linked worktrees, each with one commit.
func Repo(tb testing.TB, worktrees int) string {
	tb.Helper()
	root, err := filepath.EvalSymlinks(tb.TempDir())
	if err != nil {
		tb.Fatal(err)
	}
	repo := filepath.Join(root, "fixture")
	Git(tb, root, "init", "--quiet", "--initial-branch="+mainBranch, repo)
	write(tb, repo, "version.yaml", "major: 1\nminor: 2\npatch: 3\n")
	for i := range history {
		commit(tb, repo, fmt.Sprintf("file-%d.txt", i))
	}
	Git(tb, repo, "remote", "add", "origin", RemoteURL)
	publish(tb, repo)
	for i := range aheadOf {
		commit(tb, repo, fmt.Sprintf("ahead-%d.txt", i))
	}
	for i := range worktrees {
		addWorktree(tb, repo, filepath.Join(root, fmt.Sprintf("worktree-%d", i)), i)
	}
	for i := range changed {
		write(tb, repo, fmt.Sprintf("draft-%d.txt", i), "draft\n")
	}
	return repo
}

// Git runs git in dir and fails tb when git does.
func Git(tb testing.TB, dir string, args ...string) {
	tb.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	cmd := boundedexec.Command(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), identity...)
	if out, err := cmd.CombinedOutput(); err != nil {
		tb.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// publish makes main look pushed, since there is no remote to push to.
func publish(tb testing.TB, repo string) {
	tb.Helper()
	Git(tb, repo, "update-ref", "refs/remotes/origin/"+mainBranch, mainBranch)
	Git(tb, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+mainBranch)
	Git(tb, repo, "config", "branch."+mainBranch+".remote", "origin")
	Git(tb, repo, "config", "branch."+mainBranch+".merge", "refs/heads/"+mainBranch)
}

func addWorktree(tb testing.TB, repo, path string, i int) {
	tb.Helper()
	Git(tb, repo, "worktree", "add", "--quiet", "-b", fmt.Sprintf("feat/%d", i), path, mainBranch)
	commit(tb, path, fmt.Sprintf("work-%d.txt", i))
}

func commit(tb testing.TB, repo, name string) {
	tb.Helper()
	write(tb, repo, name, name+"\n")
	Git(tb, repo, "add", "--all")
	Git(tb, repo, "commit", "--quiet", "--message", "add "+name)
}

func write(tb testing.TB, dir, name, content string) {
	tb.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), filePerm); err != nil {
		tb.Fatal(err)
	}
}
