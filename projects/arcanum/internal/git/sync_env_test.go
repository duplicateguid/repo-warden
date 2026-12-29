package git

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// assertNoStash checks that no stash is left, neither one of a sync nor one that
// was moved to the user's.
func (e *sharedBranchEnv) assertNoStash() {
	e.t.Helper()
	if refs := gitRun(e.t, e.mine, "for-each-ref", autoStashRefs, "refs/stash"); refs != "" {
		e.t.Errorf("stash left behind: %s", refs)
	}
}

// recordingRunner notes the commands that run in the repository dir.
type recordingRunner struct {
	Runner
	commands []string
}

func (r *recordingRunner) index(prefix string) int {
	return slices.IndexFunc(r.commands, func(command string) bool { return strings.HasPrefix(command, prefix) })
}

// changes describes what is not committed: which files, and their content in the
// index and in the working tree.
func (e *sharedBranchEnv) changes() string {
	e.t.Helper()
	return strings.Join([]string{
		gitRun(e.t, e.mine, "status", "--porcelain"),
		gitRun(e.t, e.mine, "diff", "--cached"),
		gitRun(e.t, e.mine, "diff"),
	}, "\n---\n")
}

func (r *recordingRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	r.commands = append(r.commands, strings.Join(args, " "))
	return r.Runner.Run(ctx, repoPath, args...)
}

func (r *hookRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	if repoPath == r.dir {
		if answered, out, err := r.before(args); answered {
			return out, err
		}
	}
	return r.Runner.Run(ctx, repoPath, args...)
}

// hookRunner calls before ahead of a git command in the repository dir, and
// returns its answer instead of running the command when it has one.
type hookRunner struct {
	Runner
	dir    string
	before func(args []string) (answered bool, out string, err error)
}

// addSibling links a worktree to mine that has an edit and an untracked file.
func (e *sharedBranchEnv) addSibling() string {
	e.t.Helper()
	sibling := filepath.Join(e.t.TempDir(), "sibling")
	gitRun(e.t, e.mine, "worktree", "add", "-b", "sibling", sibling)
	writeTestFile(e.t, sibling, fileShared, siblingEdit)
	writeTestFile(e.t, sibling, fileWIP, siblingEdit)
	return sibling
}

func writeTestFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, dir, name, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(got) != want {
		t.Errorf("%s in %s = %q, %v, want %q", name, filepath.Base(dir), got, err, want)
	}
}

func (e *sharedBranchEnv) pushToMain(name, content string) {
	e.t.Helper()
	gitRun(e.t, e.theirs, "checkout", "main")
	writeAndCommit(e.t, e.theirs, name, content, "upstream change")
	gitRun(e.t, e.theirs, "push", "origin", "main")
}

// captureLog returns what is logged during the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &logged
}
