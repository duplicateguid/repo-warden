package server

import (
	"context"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/scanner"
)

// GitService abstracts git operations for testability. Each command is bounded
// by package git, so no call blocks for good; see git.Runner for what ending
// the context does.
type GitService interface {
	GetRepoInfo(ctx context.Context, repoPath string) (*git.RepoInfo, error)
	Fetch(ctx context.Context, repoPath string) error
	Pull(ctx context.Context, repoPath string) error
	AmendAndPush(ctx context.Context, repoPath string, message string, push bool) error
	GetLastCommitMessage(ctx context.Context, repoPath string) (string, error)
	SyncRepo(ctx context.Context, repoPath string, options ...git.SyncOption) (*git.SyncResult, error)
	ListWorktrees(ctx context.Context, repoPath string) ([]git.WorktreeInfo, error)
	WorktreePaths(ctx context.Context, repoPath string) ([]string, error)
	RemoveWorktree(ctx context.Context, repoPath, worktreePath string, force bool) error
}

// changeContext is what git runs under for a request that changes a repository.
// It does not end with the request: closing the page would otherwise stop a
// push or a sync that the user asked for, where it is hardest to say what was
// done. It ends with the server. A request that only reads uses its own context.
func (s *Server) changeContext() context.Context { return s.workContext() }

// Scanner abstracts directory scanning for testability.
type Scanner interface {
	Scan(root string) ([]string, error)
}

// ConfigSaver persists config changes.
type ConfigSaver func(*config.Config) error

type defaultGitService struct{}

func (defaultGitService) GetRepoInfo(ctx context.Context, repoPath string) (*git.RepoInfo, error) {
	return git.GetRepoInfo(ctx, repoPath)
}

func (defaultGitService) Fetch(ctx context.Context, repoPath string) error {
	return git.Fetch(ctx, repoPath)
}

func (defaultGitService) Pull(ctx context.Context, repoPath string) error {
	return git.Pull(ctx, repoPath)
}

func (defaultGitService) AmendAndPush(ctx context.Context, repoPath string, message string, push bool) error {
	return git.AmendAndPush(ctx, repoPath, message, push)
}

func (defaultGitService) GetLastCommitMessage(ctx context.Context, repoPath string) (string, error) {
	return git.GetLastCommitMessage(ctx, repoPath)
}

func (defaultGitService) SyncRepo(ctx context.Context, repoPath string, options ...git.SyncOption) (*git.SyncResult, error) {
	return git.SyncRepo(ctx, repoPath, options...)
}

func (defaultGitService) WorktreePaths(ctx context.Context, repoPath string) ([]string, error) {
	return git.WorktreePaths(ctx, repoPath)
}

func (defaultGitService) ListWorktrees(ctx context.Context, repoPath string) ([]git.WorktreeInfo, error) {
	return git.ListWorktrees(ctx, repoPath)
}

func (defaultGitService) RemoveWorktree(ctx context.Context, repoPath, worktreePath string, force bool) error {
	return git.RemoveWorktree(ctx, repoPath, worktreePath, force)
}

type defaultScanService struct{}

func (defaultScanService) Scan(root string) ([]string, error) {
	return scanner.Scan(root)
}
