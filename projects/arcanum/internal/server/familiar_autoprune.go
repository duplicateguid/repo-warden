package server

import (
	"context"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/parallel"
)

// pruner is the prune of the endpoint and of the scheduled sync.
func (s *Server) pruner() familiar.Pruner {
	return familiar.Pruner{
		ListWorktrees: s.git.ListWorktrees,
		RemoveWorktree: func(ctx context.Context, repoPath, worktreePath string) error {
			return s.git.RemoveWorktree(ctx, repoPath, worktreePath, false)
		},
		Sessions:    s.liveSessions,
		RegistryDir: s.familiars.registryDir,
		Protected:   s.otherRepoDirs,
		StaleAfter:  s.worktreeStaleAfter(),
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
	// The other repositories' worktrees are protected only once listed.
	s.loadMissingWorktrees(ctx, s.RepoPaths())
	for _, repoPath := range failed {
		familiar.ReportSyncFailed(s.logWriter, repoPath)
	}
	pruner := s.pruner()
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

// otherRepoDirs are the directories of the other tracked repositories and of
// their worktrees as last listed.
func (s *Server) otherRepoDirs(repoPath string) []string {
	return familiar.ProtectedDirs(s.RepoPaths(), repoPath, func(path string) []git.WorktreeInfo {
		state, _ := s.familiars.cache.Get(path)
		return state.Worktrees
	})
}
