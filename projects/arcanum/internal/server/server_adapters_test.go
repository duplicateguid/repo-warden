package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
)

type adapterRecordingRunner struct {
	calls []string
	errs  map[string]error
}

func (r *adapterRecordingRunner) Run(_ context.Context, repoPath string, args ...string) (string, error) {
	key := strings.Join(args, " ")
	r.calls = append(r.calls, key)
	if err := r.errs[key]; err != nil {
		return "", err
	}
	return adapterRunnerOutput(repoPath, key), nil
}

const adapterStatusCall = "status --porcelain=v2 --branch"

func adapterRunnerOutput(repoPath, key string) string {
	switch key {
	case "rev-parse --abbrev-ref HEAD", "branch --show-current":
		return "main"
	case adapterStatusCall:
		return "# branch.oid abcdef1234567890\n# branch.head main\n"
	case "log -1 --format=%h%x00%cr":
		return "abcdef1\x00just now"
	case "log -1 --format=%s":
		return "initial commit"
	case "remote get-url origin":
		return "https://github.com/example/arcanum.git"
	case "worktree list --porcelain":
		return "worktree " + repoPath + "\nHEAD abcdef1234567890\nbranch refs/heads/main\n\n"
	case "rev-list --left-right --count HEAD...@{upstream}":
		return "0\t1"
	case "rev-parse --git-dir":
		return ".git"
	case "symbolic-ref refs/remotes/origin/HEAD", "rev-parse --symbolic-full-name @{upstream}":
		return "refs/remotes/origin/main"
	case "fetch --all", "fetch --all --prune", "add -A", "commit --amend --message updated":
		return ""
	default:
		return ""
	}
}

func TestDefaultGitServiceMethodsDelegateToGitPackage(t *testing.T) {
	repoPath := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoPath, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		act      func(defaultGitService) error
		wantCall string
	}{
		{name: "get repo info", act: func(s defaultGitService) error { _, err := s.GetRepoInfo(t.Context(), repoPath); return err }, wantCall: adapterStatusCall},
		{name: "fetch", act: func(s defaultGitService) error { return s.Fetch(t.Context(), repoPath) }, wantCall: "fetch --all"},
		{name: "pull", act: func(s defaultGitService) error { return s.Pull(t.Context(), repoPath) }, wantCall: "-c merge.directoryRenames=false -c submodule.recurse=false -c pull.twohead=ort -c branch.main.mergeOptions= merge --ff-only --no-autostash --no-squash --no-overwrite-ignore refs/remotes/origin/main"},
		{name: "amend without push", act: func(s defaultGitService) error { return s.AmendAndPush(t.Context(), repoPath, "updated", false) }, wantCall: "commit --amend --message updated"},
		{name: "last commit", act: func(s defaultGitService) error { _, err := s.GetLastCommitMessage(t.Context(), repoPath); return err }, wantCall: "log -1 --format=%s"},
		{name: "sync repo", act: func(s defaultGitService) error { _, err := s.SyncRepo(t.Context(), repoPath); return err }, wantCall: "-c merge.directoryRenames=false -c submodule.recurse=false -c pull.twohead=ort -c branch.main.mergeOptions= merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}"},
		{name: "list worktrees", act: func(s defaultGitService) error { _, err := s.ListWorktrees(t.Context(), repoPath); return err }, wantCall: "worktree list --porcelain"},
		{name: "remove worktree", act: func(s defaultGitService) error {
			return s.RemoveWorktree(t.Context(), repoPath, filepath.Join(repoPath, "wt"), true)
		}, wantCall: "-c status.showUntrackedFiles=normal worktree remove --force --force -- " + filepath.Join(repoPath, "wt")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			runner := &adapterRecordingRunner{errs: map[string]error{}}
			old := git.DefaultRunner()
			git.SetRunner(runner)
			defer git.SetRunner(old)

			if err := tc.act(defaultGitService{}); err != nil {
				t.Fatalf("adapter returned error: %v", err)
			}
			if !runner.saw(tc.wantCall) {
				t.Fatalf("calls = %v, want %q", runner.calls, tc.wantCall)
			}
		})
	}
}

func (r *adapterRecordingRunner) saw(want string) bool {
	for _, call := range r.calls {
		if call == want {
			return true
		}
	}
	return false
}

func TestDefaultGitServicePropagatesErrors(t *testing.T) {
	repoPath := t.TempDir()
	runner := &adapterRecordingRunner{errs: map[string]error{"fetch --all": errors.New("fetch failed")}}
	old := git.DefaultRunner()
	git.SetRunner(runner)
	defer git.SetRunner(old)

	if (defaultGitService{}).Fetch(t.Context(), repoPath) == nil {
		t.Fatal("expected fetch error")
	}
}

func TestDefaultScanServiceScansGitRepositories(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := (defaultScanService{}).Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != repo {
		t.Fatalf("Scan() = %v, want [%s]", got, repo)
	}
}
