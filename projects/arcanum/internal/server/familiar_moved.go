package server

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

// When a session starts, ends or moves, only the repository it is in can have
// changed, so only that one is listed again.

// requestMoved has the background goroutine list the repositories of these
// directories again. It does not block and runs no git.
func (s *Server) requestMoved(dirs []string) {
	f := s.familiars
	f.dirtyMu.Lock()
	for _, dir := range dirs {
		f.moved[dir] = true
	}
	f.dirtyMu.Unlock()
	f.wakeLister()
}

// takeMoved returns the directories given to requestMoved, and clears them.
func (s *Server) takeMoved() []string {
	f := s.familiars
	f.dirtyMu.Lock()
	defer f.dirtyMu.Unlock()
	dirs := slices.Sorted(maps.Keys(f.moved))
	clear(f.moved)
	return dirs
}

// markReposOf adds the tracked repositories that dirs belong to to those that are
// to be listed. A directory outside all of them adds none.
func (s *Server) markReposOf(ctx context.Context, dirs []string) {
	if len(dirs) == 0 {
		return
	}
	paths := s.RepoPaths()
	for _, dir := range dirs {
		s.familiars.markDirty(s.reposOf(ctx, paths, dir))
	}
}

// reposOf returns the repositories among paths that dir belongs to. A checkout
// that none of them lists is new, or not tracked: git is asked whose it is. The
// repository that is known to be around it is returned as well.
func (s *Server) reposOf(ctx context.Context, paths []string, dir string) []string {
	cache := s.familiars.cache
	repos := cache.ReposAt(paths, dir)
	checkout := checkoutAt(dir)
	if checkout == "" {
		return repos
	}
	if listing := cache.ReposListing(paths, checkout); len(listing) > 0 {
		return append(repos, listing...)
	}
	worktrees, err := s.git.WorktreePaths(ctx, checkout)
	if err != nil && ctx.Err() == nil {
		s.logf("familiars: %s: %v\n", checkout, err)
	}
	if err != nil || len(worktrees) == 0 {
		return repos
	}
	// The first is the main worktree, which every listing of the repository has.
	return append(repos, cache.ReposListing(paths, worktrees[0])...)
}

// checkoutAt returns the checkout dir is in: the nearest directory, from dir up,
// that has a .git entry. It is "" when there is none.
func checkoutAt(dir string) string {
	if !filepath.IsAbs(dir) {
		return ""
	}
	for dir = filepath.Clean(dir); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}
