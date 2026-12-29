package server

import (
	"context"
	"net/http"
	"path/filepath"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/parallel"
)

// loadWorktrees lists the worktrees of a repository and remembers them.
func (s *Server) loadWorktrees(ctx context.Context, repoPath string) ([]git.WorktreeInfo, error) {
	cache := s.familiars.cache
	ticket := cache.Ticket()
	worktrees, err := s.git.ListWorktrees(ctx, repoPath)
	if ctx.Err() != nil {
		// Nothing was learned about the repository.
		return nil, ctx.Err()
	}
	if err != nil {
		// Remember a repository that could not be listed, so that the poll
		// does not ask for it again and again.
		if _, known := cache.Get(repoPath); !known || !isExistingDir(repoPath) {
			cache.Store(repoPath, ticket, familiar.RepoState{Unlisted: isExistingDir(repoPath)})
		}
		return nil, err
	}
	// A repository without an origin remote has no URL, which is not an error here.
	remoteURL, _ := git.GetRemoteURL(ctx, repoPath)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cache.Store(repoPath, ticket, familiar.RepoState{
		Worktrees: worktrees, Remote: extractRepoFullName(remoteURL), IsGitHub: git.IsGitHubURL(remoteURL),
	})
	return worktrees, nil
}

// readRepoInfo is GetRepoInfo, remembering the worktrees it found.
func (s *Server) readRepoInfo(ctx context.Context, repoPath string) (*git.RepoInfo, error) {
	cache := s.familiars.cache
	ticket := cache.Ticket()
	info, err := s.git.GetRepoInfo(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	state := familiar.RepoState{Worktrees: info.Worktrees, Remote: extractRepoFullName(info.RemoteURL), IsGitHub: info.IsGitHub}
	if len(state.Worktrees) == 0 {
		cached, _ := cache.Get(repoPath)
		state.Worktrees = []git.WorktreeInfo{onlyWorktree(cached.Worktrees, repoPath, info)}
	}
	cache.Store(repoPath, ticket, state)
	return info, nil
}

// onlyWorktree is the main checkout of a repository without linked worktrees,
// which git.RepoInfo does not list. What the RepoInfo lacks is kept from the
// last listing.
func onlyWorktree(cached []git.WorktreeInfo, repoPath string, info *git.RepoInfo) git.WorktreeInfo {
	wt := git.WorktreeInfo{IsMain: true}
	if len(cached) == 1 && cached[0].IsMain {
		wt = cached[0]
	} else if resolved, err := filepath.EvalSymlinks(repoPath); err == nil {
		// Sessions report resolved directories, as git does.
		wt.Path = resolved
	} else {
		wt.Path = repoPath
	}
	wt.Branch, wt.Detached = info.Branch, info.Branch == detachedBranch
	if wt.Detached {
		wt.Branch = ""
	}
	wt.Status, wt.UncommittedChanges = info.Status, info.UncommittedChanges
	wt.Ahead, wt.Behind = info.Ahead, info.Behind
	return wt
}

// loadMissingWorktrees lists the repositories that have not been listed yet. A
// repository that cannot be listed has no rows.
func (s *Server) loadMissingWorktrees(ctx context.Context, paths []string) {
	parallel.Map(s.familiars.cache.Missing(paths), func(_ int, repoPath string) struct{} {
		s.loadAndLog(ctx, repoPath)
		return struct{}{}
	})
}

func (s *Server) loadAndLog(ctx context.Context, repoPath string) {
	if _, err := s.loadWorktrees(ctx, repoPath); err != nil && ctx.Err() == nil {
		s.logf("familiars: %s: %v\n", repoPath, err)
	}
}

// requestWorktrees has the background goroutine list these repositories again.
// It does not block.
func (s *Server) requestWorktrees(paths ...string) {
	if len(paths) == 0 {
		return
	}
	s.familiars.markDirty(paths)
	s.familiars.wakeLister()
}

func (f *familiarService) markDirty(paths []string) {
	f.dirtyMu.Lock()
	defer f.dirtyMu.Unlock()
	for _, path := range paths {
		f.dirty[path] = true
	}
}

// wakeLister has the background goroutine look at what was requested.
func (f *familiarService) wakeLister() {
	select {
	case f.kick <- struct{}{}:
	default:
	}
}

func (s *Server) requestAllWorktrees() {
	s.requestWorktrees(s.RepoPaths()...)
}

// takeRequested returns the repositories waiting to be listed, and clears them.
func (s *Server) takeRequested() []string {
	f := s.familiars
	f.dirtyMu.Lock()
	defer f.dirtyMu.Unlock()
	paths := make([]string, 0, len(f.dirty))
	for path := range f.dirty {
		paths = append(paths, path)
	}
	clear(f.dirty)
	return paths
}

// listRequestedWorktrees lists what requestWorktrees asks for until ctx is done.
func (s *Server) listRequestedWorktrees(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.familiars.kick:
		}
		s.markReposOf(ctx, s.takeMoved())
		parallel.Map(s.takeRequested(), func(_ int, repoPath string) struct{} {
			if ctx.Err() == nil {
				s.loadAndLog(ctx, repoPath)
			}
			return struct{}{}
		})
		if ctx.Err() == nil {
			s.reloadLineage()
		}
	}
}

// refreshingWorktrees runs next, which changes a repository's worktrees, and
// then has them listed again, so that a change that failed part of the way is
// not missed.
func (s *Server) refreshingWorktrees(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r)
		if repoPath := s.findRepoByID(chi.URLParam(r, "id")); repoPath != "" {
			s.requestWorktrees(repoPath)
		}
	}
}
