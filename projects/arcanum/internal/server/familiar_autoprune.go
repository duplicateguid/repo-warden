package server

import (
	"context"
	"errors"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/parallel"
)

// pruner is the prune of the endpoint and of the scheduled sync. It asks each
// repository for its worktrees once, so it is not to be kept beyond one request
// or run.
func (s *Server) pruner(ctx context.Context) familiar.Pruner {
	worktreePaths := familiar.ListOnce(func(path string) ([]string, error) {
		return s.git.WorktreePaths(ctx, path)
	})
	return familiar.Pruner{
		ListWorktrees: s.git.ListWorktrees,
		RemoveWorktree: func(ctx context.Context, repoPath, worktreePath string) error {
			return s.git.RemoveWorktree(ctx, repoPath, worktreePath, false)
		},
		Sessions:    s.liveSessions,
		RegistryDir: s.familiars.registryDir,
		Protected: func(repoPath string) ([]string, error) {
			return familiar.ProtectedDirs(s.RepoPaths(), repoPath, worktreePaths)
		},
		StaleAfter: s.worktreeStaleAfter(),
		Hold:       s.holdWorktree(ctx),
	}
}

// holdWorktree holds a worktree for a prune to remove it, so that no sync is at
// work in it. waiting is for the wait until another worktree of the repository
// is done. A worktree with a rebase that an agent has is not held: it is kept.
func (s *Server) holdWorktree(waiting context.Context) func(repoPath, worktreePath string) (func(), error) {
	return func(repoPath, worktreePath string) (func(), error) {
		release, err := s.locks.AcquireWorktree(waiting, repoPath, worktreePath)
		if err != nil {
			return nil, err
		}
		if s.agentAt(worktreePath) {
			release()
			return nil, errAgentAtWork
		}
		return release, nil
	}
}

// autoPruneWorktrees runs after a scheduled sync. When worktree_auto_prune is on
// it prunes each synced repository, then lists their worktrees again and, when
// any was removed, tells open pages. A repository whose sync failed is only
// logged.
func (s *Server) autoPruneWorktrees(ctx context.Context, synced, failed []string) {
	s.reloadConfigIfChanged()
	var enabled bool
	s.readConfig(func() { enabled = s.cfg.WorktreeAutoPrune })
	if !enabled {
		return
	}
	for _, repoPath := range failed {
		familiar.ReportSyncFailed(s.logWriter, repoPath)
	}
	pruner := s.pruner(ctx)
	removed := 0
	for _, repoPath := range synced {
		removed += pruner.ReportPrune(ctx, s.logWriter, repoPath)
	}
	parallel.Map(synced, func(_ int, repoPath string) struct{} {
		s.loadAndLog(ctx, repoPath)
		return struct{}{}
	})
	if removed > 0 && s.familiarsEnabled() {
		s.publishFamiliarChanged()
	}
}

var errNotListed = errors.New("they were not read yet, or reading them failed")

// lastKnownRepoDirs are the directories a prune of repoPath would protect, as
// far as the worktrees were already listed: it runs no git.
func (s *Server) lastKnownRepoDirs(repoPath string) ([]string, error) {
	return familiar.ProtectedDirs(s.RepoPaths(), repoPath, func(path string) ([]string, error) {
		state, known := s.familiars.cache.Get(path)
		if !known || state.Unlisted {
			return nil, errNotListed
		}
		dirs := make([]string, len(state.Worktrees))
		for i, wt := range state.Worktrees {
			dirs[i] = wt.Path
		}
		return dirs, nil
	})
}
