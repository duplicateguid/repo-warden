package server

import (
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/scanner"
)

// GitService abstracts git operations for testability.
type GitService interface {
	GetRepoInfo(repoPath string) (*git.RepoInfo, error)
	Fetch(repoPath string) error
	Pull(repoPath string) error
	AmendAndPush(repoPath string, message string, push bool) error
	GetLastCommitMessage(repoPath string) (string, error)
	SyncRepo(repoPath string) (*git.SyncResult, error)
	ListWorktrees(repoPath string) ([]git.WorktreeInfo, error)
	RemoveWorktree(repoPath, worktreePath string, force bool) error
}

// Scanner abstracts directory scanning for testability.
type Scanner interface {
	Scan(root string) ([]string, error)
}

// ConfigSaver persists config changes.
type ConfigSaver func(*config.Config) error

type defaultGitService struct{}

func (defaultGitService) GetRepoInfo(repoPath string) (*git.RepoInfo, error) {
	return git.GetRepoInfo(repoPath)
}

func (defaultGitService) Fetch(repoPath string) error {
	return git.Fetch(repoPath)
}

func (defaultGitService) Pull(repoPath string) error {
	return git.Pull(repoPath)
}

func (defaultGitService) AmendAndPush(repoPath string, message string, push bool) error {
	return git.AmendAndPush(repoPath, message, push)
}

func (defaultGitService) GetLastCommitMessage(repoPath string) (string, error) {
	return git.GetLastCommitMessage(repoPath)
}

func (defaultGitService) SyncRepo(repoPath string) (*git.SyncResult, error) {
	return git.SyncRepo(repoPath)
}

func (defaultGitService) ListWorktrees(repoPath string) ([]git.WorktreeInfo, error) {
	return git.ListWorktrees(repoPath)
}

func (defaultGitService) RemoveWorktree(repoPath, worktreePath string, force bool) error {
	return git.RemoveWorktree(repoPath, worktreePath, force)
}

type defaultScanService struct{}

func (defaultScanService) Scan(root string) ([]string, error) {
	return scanner.Scan(root)
}
