package cmd

import (
	"os"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
)

// sessionRegistryFn is a test seam so that tests never read the real session
// registry.
var sessionRegistryFn = familiar.DefaultRegistryDir

// autoPruneAfterSync runs the worktree prune for the synced repositories when
// worktree_auto_prune is on, and reports those whose sync failed. A dry run
// removes nothing.
func autoPruneAfterSync(cfg *config.Config, synced, failed []string, dryRun bool) {
	if !cfg.WorktreeAutoPrune || dryRun {
		return
	}
	for _, repoPath := range failed {
		familiar.ReportSyncFailed(os.Stdout, repoPath)
	}
	pruner := familiar.Pruner{
		ListWorktrees: git.ListWorktrees,
		RemoveWorktree: func(repoPath, worktreePath string) error {
			return git.RemoveWorktree(repoPath, worktreePath, false)
		},
		StaleAfter: cfg.WorktreeStaleAfter(),
		Protected: func(repoPath string) []string {
			return familiar.ProtectedDirs(cfg.RepoPaths(), repoPath, listedWorktrees)
		},
	}
	dir, err := sessionRegistryFn()
	if err != nil {
		pruner.Sessions = func() (familiar.Snapshot, error) { return familiar.Snapshot{}, err }
	} else {
		pruner.Sessions = familiar.NewRegistry(dir, nil).Sessions
		pruner.RegistryDir = dir
	}
	for _, repoPath := range synced {
		pruner.ReportPrune(os.Stdout, repoPath)
	}
}

// listedWorktrees are the worktrees of a repository, none when it cannot be
// listed: its own directory is still protected.
func listedWorktrees(repoPath string) []git.WorktreeInfo {
	worktrees, _ := git.ListWorktrees(repoPath)
	return worktrees
}
