package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/config"
	arcgit "udit.ca/arcanum/internal/git"
)

type gitStubResult struct {
	out string
	err error
}

type gitStubRunner struct {
	mu        sync.Mutex
	responses map[string]gitStubResult
	calls     []string
}

func newGitStubRunner() *gitStubRunner {
	return &gitStubRunner{responses: map[string]gitStubResult{}}
}

func (r *gitStubRunner) Run(_ context.Context, repoPath string, args ...string) (string, error) {
	if len(args) > 2 && args[0] == "stash" && args[1] == "create" {
		// The message is different each time.
		args = args[:2]
	}
	key := gitStubKey(repoPath, args...)
	r.mu.Lock()
	r.calls = append(r.calls, key)
	result, ok := r.responses[key]
	if !ok {
		result, ok = r.responses[gitStubKey("*", args...)]
	}
	r.mu.Unlock()
	if ok {
		return result.out, result.err
	}
	return "", errors.New("unexpected git command: " + key)
}

func (r *gitStubRunner) set(repoPath string, out string, err error, args ...string) {
	r.responses[gitStubKey(repoPath, args...)] = gitStubResult{out: out, err: err}
}

func (r *gitStubRunner) setAny(out string, err error, args ...string) {
	r.set("*", out, err, args...)
}

func gitStubKey(repoPath string, args ...string) string {
	return repoPath + "\x00" + strings.Join(args, "\x00")
}

func installGitStub(t *testing.T, r *gitStubRunner) {
	t.Helper()
	useGitRunner(t, r)
}

func useGitRunner(t *testing.T, r arcgit.Runner) {
	t.Helper()
	previous := arcgit.DefaultRunner()
	arcgit.SetRunner(r)
	t.Cleanup(func() { arcgit.SetRunner(previous) })
}

func writeTestConfig(t *testing.T, cfg *config.Config) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
}

func makeRepoDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("make repo dir: %v", err)
	}
	return dir
}

func seedRepoInfo(r *gitStubRunner, repoPath, branch, status, remote string) {
	r.set(repoPath, branch, nil, "rev-parse", "--abbrev-ref", "HEAD")
	r.set(repoPath, status, nil, "status", "--porcelain")
	r.set(repoPath, "origin/main", nil, "rev-parse", "--abbrev-ref", "@{upstream}")
	r.set(repoPath, "0\t0", nil, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	r.set(repoPath, "1 minute ago", nil, "log", "-1", "--format=%cr")
	r.set(repoPath, "abc123", nil, "rev-parse", "--short", "HEAD")
	if remote != "" {
		r.set(repoPath, remote, nil, "remote", "get-url", "origin")
	}
}

// seedPullSuccess answers a pull that can fast-forward.
func seedPullSuccess(r *gitStubRunner, repoPath string) {
	const upstream = "refs/remotes/origin/main"
	r.set(repoPath, "", nil, "fetch", "--all", "--prune")
	r.set(repoPath, upstream, nil, "rev-parse", "--symbolic-full-name", "@{upstream}")
	r.set(repoPath, "", nil, "pull", "--ff-only", "--no-recurse-submodules", ".", upstream)
}

func seedSyncSuccess(r *gitStubRunner, repoPath string) {
	r.set(repoPath, ".git", nil, "rev-parse", "--git-dir")
	r.set(repoPath, "", nil, "stash", "create")
	r.set(repoPath, "0\t1", nil, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	r.set(repoPath, "refs/remotes/origin/main", nil, "symbolic-ref", "refs/remotes/origin/HEAD")
	r.set(repoPath, "main", nil, "rev-parse", "--abbrev-ref", "HEAD")
	r.set(repoPath, "", nil, "fetch", "--all", "--prune")
	r.set(repoPath, "", nil, "merge", "--ff-only", "--no-overwrite-ignore", "@{upstream}")
}
