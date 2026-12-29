package server

import (
	"context"
	"time"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
)

// repoResponse is a repository as the repository list sends it.
type repoResponse struct {
	*git.RepoInfo
	familiar.RepoSummary
}

// prKey identifies the branch a pull request is for.
type prKey struct {
	repo, branch string
}

// attachPRs sets the pull request of each row whose branch has one in the
// cached pull request list.
func (s *Server) attachPRs(paths []string, rows []familiar.Familiar) {
	remotes := make(map[string]string, len(paths))
	for _, path := range paths {
		state, _ := s.familiars.cache.Get(path)
		remotes[git.PathToID(path)] = state.Remote
	}
	prs := s.prsByBranch()
	for i := range rows {
		wt := rows[i].Worktree
		if wt == nil {
			continue
		}
		if ref, ok := prs[prKey{repo: remotes[rows[i].RepoID], branch: wt.Branch}]; ok {
			rows[i].PR = &ref
		}
	}
}

// attachCleanup sets on each row with a linked worktree what a clean-up would
// do with it: the decision of the prune endpoint, over the cached worktrees.
// snap and readErr are what reading the sessions returned.
func (s *Server) attachCleanup(ctx context.Context, paths []string, rows []familiar.Familiar, snap familiar.Snapshot, readErr error) {
	pruner := s.pruner(ctx)
	pruner.Protected = s.lastKnownRepoDirs
	decisions := make(map[string]map[string]familiar.Cleanup, len(paths))
	for _, path := range paths {
		state, _ := s.familiars.cache.Get(path)
		decisions[git.PathToID(path)] = pruner.Preview(path, state.Worktrees, snap, readErr)
	}
	for i := range rows {
		wt := rows[i].Worktree
		if wt == nil {
			continue
		}
		if decision, ok := decisions[rows[i].RepoID][wt.Path]; ok {
			rows[i].Cleanup = &decision
		}
	}
}

// prsByBranch indexes the cached pull requests by the branch they are for.
func (s *Server) prsByBranch() map[prKey]familiar.PRRef {
	s.prCacheMu.RLock()
	defer s.prCacheMu.RUnlock()
	prs := make(map[prKey]familiar.PRRef, len(s.prCache))
	for _, pr := range s.prCache {
		// A head branch named like its base is a fork's default branch, not
		// the local branch of that name.
		if pr.RepoFullName == "" || pr.HeadBranch == "" || pr.HeadBranch == pr.BaseBranch {
			continue
		}
		prs[prKey{repo: pr.RepoFullName, branch: pr.HeadBranch}] = familiar.PRRef{
			Number: pr.Number, URL: pr.URL, State: pr.State, IsDraft: pr.IsDraft,
			Title: pr.Title, Checks: pr.CheckStatus, Review: pr.ReviewDecision,
		}
	}
	return prs
}

// refreshStalePRs fetches the pull request list in the background when it has
// outlived its TTL, trying at most once per prRetryDelay. Its completion is
// announced, so the rows pick the pull requests up on the next request.
func (s *Server) refreshStalePRs() {
	f := s.familiars
	if f.fetchPRs == nil {
		return
	}
	ttl := s.prCacheTTL()
	s.prCacheMu.RLock()
	stale := time.Since(s.prCacheTime) > ttl
	s.prCacheMu.RUnlock()

	f.prMu.Lock()
	due := stale && time.Since(f.prAttempt) > prRetryDelay
	if due {
		f.prAttempt = time.Now()
	}
	f.prMu.Unlock()
	if due {
		f.fetchPRs()
	}
}

// worktreeViews adds to each worktree of the repository at repoPath its state,
// most urgent session and pull request. When the sessions are unknown the
// worktrees are returned without them.
func (s *Server) worktreeViews(repoPath string, worktrees []git.WorktreeInfo) []familiar.Worktree {
	views := make([]familiar.Worktree, len(worktrees))
	for i, wt := range worktrees {
		views[i] = familiar.Worktree{WorktreeInfo: wt}
	}
	snap, err := s.shownSessions()
	if sessionsUnknown(snap, err) {
		return views
	}
	// With the aspect off no sessions are read, so none can be ruled out.
	sessionsConsidered := s.familiarsEnabled()

	paths := s.RepoPaths()
	rows := s.repoRows(paths, repoPath, worktrees, snap.Sessions)
	s.attachPRs(paths, rows)

	byPath := make(map[string]familiar.Familiar, len(rows))
	// Rows are most urgent first, so the first of a worktree is its state.
	for i := len(rows) - 1; i >= 0; i-- {
		byPath[rows[i].Worktree.Path] = rows[i]
	}
	for i := range views {
		row, ok := byPath[views[i].Path]
		if !ok {
			continue
		}
		views[i].State, views[i].StateSince = row.State, row.StateSince
		views[i].Session, views[i].PR = row.Session, row.PR
		views[i].NothingToLose = sessionsConsidered && row.NothingToLose
	}
	return views
}

// repoRows are the rows of one repository, joined among all of them so that a
// session in a nested repository is not counted for the outer one. The
// repository comes first, so that it keeps the worktrees another entry lists
// too.
func (s *Server) repoRows(paths []string, repoPath string, worktrees []git.WorktreeInfo, sessions []familiar.Session) []familiar.Familiar {
	var others []string
	for _, path := range paths {
		if path != repoPath {
			others = append(others, path)
		}
	}
	repo := familiar.NewRepo(repoPath, worktrees)
	repos := append([]familiar.Repo{repo}, s.familiars.cache.Repos(others)...)

	var rows []familiar.Familiar
	for _, row := range s.joinFamiliars(repos, sessions).Rows {
		if row.RepoID == repo.ID {
			rows = append(rows, row)
		}
	}
	return rows
}

// summariseRepos adds to each listed repository what its card shows of its
// worktrees. repos is in the order of paths.
func (s *Server) summariseRepos(paths []string, repos []*git.RepoInfo) []repoResponse {
	states := s.worktreeStates(paths)
	out := make([]repoResponse, len(repos))
	for i, info := range repos {
		out[i] = repoResponse{RepoInfo: info, RepoSummary: familiar.RepoSummary{
			WorktreeState: s.mostUrgentOf(paths[i], states),
			WorktreeCount: linkedCount(info.Worktrees),
		}}
	}
	return out
}

// worktreeStates is the most urgent state of each worktree by path, empty when
// the sessions are unknown.
func (s *Server) worktreeStates(paths []string) map[string]familiar.WorktreeState {
	states := map[string]familiar.WorktreeState{}
	snap, err := s.shownSessions()
	if sessionsUnknown(snap, err) {
		return states
	}
	// Rows are most urgent first.
	for _, row := range s.joinFamiliars(s.familiars.cache.Repos(paths), snap.Sessions).Rows {
		if _, seen := states[row.Worktree.Path]; !seen {
			states[row.Worktree.Path] = row.State
		}
	}
	return states
}

// mostUrgentOf is the most urgent of the states of a repository's worktrees,
// which it may share with another entry.
func (s *Server) mostUrgentOf(repoPath string, states map[string]familiar.WorktreeState) familiar.WorktreeState {
	var most familiar.WorktreeState
	cached, _ := s.familiars.cache.Get(repoPath)
	for _, wt := range cached.Worktrees {
		if state, ok := states[wt.Path]; ok && state.Urgency() < most.Urgency() {
			most = state
		}
	}
	return most
}

// linkedCount counts the worktrees other than the main checkout.
func linkedCount(worktrees []git.WorktreeInfo) int {
	count := 0
	for _, wt := range worktrees {
		if !wt.IsMain {
			count++
		}
	}
	return count
}
