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
	for len(args) > 2 && args[0] == "-c" {
		args = args[2:]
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

// seedRepoInfo answers a status read. files are the lines git status has for the
// changed files.
func seedRepoInfo(r *gitStubRunner, repoPath, branch, files, remote string) {
	headers := "# branch.oid abc123\n# branch.head " + branch + "\n# branch.upstream origin/main\n# branch.ab +0 -0\n"
	r.set(repoPath, branch, nil, "rev-parse", "--abbrev-ref", "HEAD")
	r.set(repoPath, headers+files, nil, "status", "--porcelain=v2", "--branch")
	r.set(repoPath, "origin/main", nil, "rev-parse", "--abbrev-ref", "@{upstream}")
	r.set(repoPath, "abc123\x001 minute ago", nil, "log", "-1", "--format=%h%x00%cr")
	if remote != "" {
		r.set(repoPath, remote, nil, "remote", "get-url", "origin")
	}
}

// seedPullSuccess answers a pull that can fast-forward.
func seedPullSuccess(r *gitStubRunner, repoPath string) {
	const upstream = "refs/remotes/origin/main"
	r.set(repoPath, "", nil, "fetch", "--all", "--prune")
	r.set(repoPath, upstream, nil, "rev-parse", "--symbolic-full-name", "@{upstream}")
	r.set(repoPath, "0\t1", nil, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	r.set(repoPath, "main", nil, "rev-parse", "--abbrev-ref", "HEAD")
	r.set(repoPath, "", nil, "diff", "--raw", "-z", "--no-renames", "--ignore-submodules=none", "HEAD", upstream, "--")
	r.set(repoPath, "", nil, "status", "--porcelain=v2", "-z", "--untracked-files=no", "--ignore-submodules=dirty", "--no-renames")
	r.set(repoPath, "", nil, "merge", "--ff-only", "--no-autostash", "--no-squash", "--no-overwrite-ignore", upstream)
}

func seedSyncSuccess(r *gitStubRunner, repoPath string) {
	r.set(repoPath, ".git", nil, "rev-parse", "--git-dir")
	r.set(repoPath, "", nil, "diff", "--raw", "-z", "--no-renames", "--ignore-submodules=none", "HEAD", "@{upstream}", "--")
	r.set(repoPath, "", nil, "status", "--porcelain=v2", "-z", "--untracked-files=no", "--ignore-submodules=dirty", "--no-renames")
	r.set(repoPath, "", nil, "ls-files", "-v", "-z")
	r.set(repoPath, "0\t1", nil, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	r.set(repoPath, "refs/remotes/origin/main", nil, "symbolic-ref", "refs/remotes/origin/HEAD")
	r.set(repoPath, "main", nil, "rev-parse", "--abbrev-ref", "HEAD")
	r.set(repoPath, "", nil, "fetch", "--all", "--prune")
	r.set(repoPath, "", nil, "merge", "--ff-only", "--no-autostash", "--no-squash", "--no-overwrite-ignore", "@{upstream}")
}
