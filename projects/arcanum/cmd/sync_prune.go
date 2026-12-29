package cmd

import (
	"context"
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
// removes nothing, and neither does a sync that was interrupted.
func autoPruneAfterSync(ctx context.Context, cfg *config.Config, synced, failed []string, dryRun bool) {
	if !cfg.WorktreeAutoPrune || dryRun || ctx.Err() != nil {
		return
	}
	for _, repoPath := range failed {
		familiar.ReportSyncFailed(os.Stdout, repoPath)
	}
	worktreePaths := familiar.ListOnce(func(path string) ([]string, error) {
		return git.WorktreePaths(ctx, path)
	})
	pruner := familiar.Pruner{
		ListWorktrees: git.ListWorktrees,
		RemoveWorktree: func(ctx context.Context, repoPath, worktreePath string) error {
			return git.RemoveWorktree(ctx, repoPath, worktreePath, false)
		},
		StaleAfter: cfg.WorktreeStaleAfter(),
		Protected: func(repoPath string) ([]string, error) {
			return familiar.ProtectedDirs(cfg.RepoPaths(), repoPath, worktreePaths)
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
		pruner.ReportPrune(ctx, os.Stdout, repoPath)
	}
}
