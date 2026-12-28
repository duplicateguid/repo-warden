package refresh

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
)

const cancelBudget = 20 * time.Second

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// TestCancelDuringAFastForward ends the context while git writes the files of
// the checked-out branch. Stopped there, it would leave some of them.
func TestCancelDuringAFastForward(t *testing.T) {
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		t.Setenv(name, value)
	}
	root := t.TempDir()
	upstream, repo := filepath.Join(root, "upstream"), filepath.Join(root, "repo")
	started, finish, smudge := filepath.Join(root, "started"), filepath.Join(root, "finish"), filepath.Join(root, "smudge")
	runGit(t, root, "init", "-b", "main", upstream)
	runGit(t, upstream, "commit", "--allow-empty", "-m", "first")
	runGit(t, root, "clone", upstream, repo)
	writeFile(t, filepath.Join(upstream, ".gitattributes"), "*.slow filter=slow\n", 0o600)
	writeFile(t, filepath.Join(upstream, "a.slow"), "new\n", 0o600)
	runGit(t, upstream, "add", "-A")
	runGit(t, upstream, "commit", "-m", "second")
	writeFile(t, smudge, "#!/bin/sh\n: > '"+started+"'\nwhile [ ! -e '"+finish+"' ]; do sleep 0.02; done\nexec cat\n", 0o755)
	runGit(t, repo, "config", "filter.slow.smudge", smudge)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan *RepoResult, 1)
	go func() { done <- RefreshRepo(ctx, repo, git.DefaultRunner()) }()
	for deadline := time.Now().Add(cancelBudget); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the fast-forward did not start")
		}
	}
	cancel()
	time.Sleep(100 * time.Millisecond)
	writeFile(t, finish, "", 0o600)
	select {
	case result := <-done:
		if len(result.Branches) != 1 || result.Branches[0].Status != StatusUpdated {
			t.Errorf("result = %+v", result)
		}
	case <-time.After(cancelBudget):
		t.Fatal("RefreshRepo() did not return")
	}
	if status := runGit(t, repo, "status", "--porcelain"); status != "" {
		t.Errorf("status = %q, want a clean working tree", status)
	}
	if runGit(t, repo, "rev-parse", "HEAD") != runGit(t, upstream, "rev-parse", "HEAD") {
		t.Error("the branch was not updated")
	}
}
