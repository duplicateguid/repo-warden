package server

// The pull request badges of the repository cards. They are answered from the
// cached pull request list, and from what `gh pr view` last said about a branch
// that the list's searches do not cover.

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/git"
	gh "udit.ca/arcanum/internal/github"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	jsonKeyPR   = "pr"
	queryBranch = "branch"
)

// errNoGH is returned when a badge needs gh and it is not installed.
var errNoGH = errors.New(errGHNotFound)

// branchBadgeKey is a branch of a tracked repository.
type branchBadgeKey struct {
	repoPath, branch string
}

// branchBadge is what `gh pr view` said about a branch. pr is nil when the
// branch had no open pull request.
type branchBadge struct {
	pr    *gh.PRInfo
	asked time.Time
}

// badgeCache remembers the answers of `gh pr view`. Its zero value is ready to
// use, and it is safe for concurrent use.
type badgeCache struct {
	mu      sync.Mutex
	entries map[branchBadgeKey]branchBadge
}

// get returns the answer for key, unless it was asked for before notBefore.
func (c *badgeCache) get(key branchBadgeKey, notBefore time.Time) (*gh.PRInfo, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || entry.asked.Before(notBefore) {
		return nil, false
	}
	return entry.pr, true
}

// put stores the answer for key, and drops those asked for before expired.
func (c *badgeCache) put(key branchBadgeKey, entry branchBadge, expired time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[branchBadgeKey]branchBadge{}
	}
	for old, stored := range c.entries {
		if stored.asked.Before(expired) {
			delete(c.entries, old)
		}
	}
	c.entries[key] = entry
}

// badgeSource is what badges are answered from without running gh.
type badgeSource struct {
	listed    map[prKey]*gh.PRInfo
	cache     *badgeCache
	notBefore time.Time
}

// badgeSource reads the pull request list and says how old a remembered answer
// may be: no older than the list's TTL, nor than the fetch of the list.
func (s *Server) badgeSource() badgeSource {
	notBefore := time.Now().Add(-s.prCacheTTL())

	s.prCacheMu.RLock()
	defer s.prCacheMu.RUnlock()
	if s.prCacheAsked.After(notBefore) {
		notBefore = s.prCacheAsked
	}
	listed := make(map[prKey]*gh.PRInfo, len(s.prCache))
	for _, pr := range s.prCache {
		if key, ok := localBranchKey(pr); ok {
			info := pr.Info()
			listed[key] = &info
		}
	}
	return badgeSource{listed: listed, cache: &s.badges, notBefore: notBefore}
}

// localBranchKey is the local branch a listed pull request belongs to, and
// false when it cannot be told.
func localBranchKey(pr prItem) (prKey, bool) {
	// A head branch named like its base is a fork's default branch, not
	// the local branch of that name.
	if pr.RepoFullName == "" || pr.HeadBranch == "" || pr.HeadBranch == pr.BaseBranch {
		return prKey{}, false
	}
	// Someone else's fork has branches of its own, whatever they are named.
	if pr.IsCrossRepository && !pr.ViewerDidAuthor {
		return prKey{}, false
	}
	return prKey{repo: pr.RepoFullName, branch: pr.HeadBranch}, true
}

// lookup returns the pull request of a branch, nil for none, and false when it
// is not known. An empty remote is in no list, so only a remembered answer is
// left for it.
func (b badgeSource) lookup(repoPath, remote, branch string) (*gh.PRInfo, bool) {
	if pr, ok := b.listed[prKey{repo: remote, branch: branch}]; ok {
		return pr, true
	}
	return b.cache.get(branchBadgeKey{repoPath: repoPath, branch: branch}, b.notBefore)
}

// prBadge is the cached answer for the branch checked out in a repository. PR is
// null when it has no open pull request.
type prBadge struct {
	Branch string     `json:"branch"`
	PR     *gh.PRInfo `json:"pr"`
}

// prBadgesResponse is the response shape for GET /api/prs/badges.
type prBadgesResponse struct {
	// Badges is keyed by repository ID. A repository that is absent has no
	// cached answer: ask for it by itself.
	Badges map[string]prBadge `json:"badges"`
}

// handlePRBadges answers for every card at once, running neither git nor gh in
// the request. A stale pull request list is fetched again in the background.
func (s *Server) handlePRBadges(w http.ResponseWriter, _ *http.Request) {
	s.refreshStalePRs()

	source := s.badgeSource()
	badges := map[string]prBadge{}
	for _, repoPath := range s.RepoPaths() {
		if badge, ok := s.cachedBadge(source, repoPath); ok {
			badges[git.PathToID(repoPath)] = badge
		}
	}
	writeJSON(w, http.StatusOK, prBadgesResponse{Badges: badges})
}

// cachedBadge is the badge of a repository as far as the caches can tell.
func (s *Server) cachedBadge(source badgeSource, repoPath string) (prBadge, bool) {
	state, ok := s.familiars.cache.Get(repoPath)
	if !ok || !state.IsGitHub {
		return prBadge{}, false
	}
	branch, ok := checkedOutBranch(state.Worktrees)
	if !ok {
		return prBadge{}, false
	}
	if branch == detachedBranch {
		return prBadge{Branch: branch}, true
	}
	pr, ok := source.lookup(repoPath, state.Remote, branch)
	return prBadge{Branch: branch, PR: pr}, ok
}

// checkedOutBranch is the branch of the main checkout, spelled as git.RepoInfo
// spells it.
func checkedOutBranch(worktrees []git.WorktreeInfo) (string, bool) {
	for _, wt := range worktrees {
		if !wt.IsMain {
			continue
		}
		if wt.Detached {
			return detachedBranch, true
		}
		return wt.Branch, wt.Branch != ""
	}
	return "", false
}

// githubRemote says whether a repository's origin is on GitHub, and gives its
// "owner/repo", which is "" when the URL gives no name. git is only asked about
// a repository not yet listed.
func (s *Server) githubRemote(ctx context.Context, repoPath string) (name string, isGitHub bool) {
	if state, ok := s.familiars.cache.Get(repoPath); ok && !state.Unlisted {
		return state.Remote, state.IsGitHub
	}
	// A repository without an origin remote has no URL, and is not on GitHub.
	remoteURL, _ := git.GetRemoteURL(ctx, repoPath)
	return git.GitHubFullName(remoteURL), git.IsGitHubURL(remoteURL)
}

func (s *Server) handleRepoPR(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	pr, err := s.branchPR(r.Context(), repoPath, r.URL.Query().Get(queryBranch))
	if errors.Is(err, errNoGH) {
		writeJSON(w, http.StatusServiceUnavailable, errorBody(errGHNotFound))
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]*gh.PRInfo{jsonKeyPR: pr})
}

// branchPR returns the open pull request of a branch, of the checked-out one
// when branch is empty, and nil when there is none.
func (s *Server) branchPR(ctx context.Context, repoPath, branch string) (*gh.PRInfo, error) {
	remote, isGitHub := s.githubRemote(ctx, repoPath)
	if !isGitHub {
		return nil, nil
	}
	if branch == "" {
		current, err := git.GetCurrentBranch(ctx, repoPath)
		if err != nil {
			return nil, err
		}
		branch = current
	}
	if branch == detachedBranch {
		return nil, nil
	}
	if pr, ok := s.badgeSource().lookup(repoPath, remote, branch); ok {
		return pr, nil
	}
	return s.viewBranchPR(repoPath, branch)
}

// viewBranchPR asks gh about a branch and remembers the answer.
func (s *Server) viewBranchPR(repoPath, branch string) (*gh.PRInfo, error) {
	expandedPath := shellenv.ExpandedPath()
	ghPath, err := lookPathFn("gh", expandedPath)
	if err != nil {
		return nil, errNoGH
	}

	ctx, cancel := s.ghReadContext()
	defer cancel()
	asked := time.Now()
	pr, err := gh.GetPRForBranch(ctx, repoPath, branch, ghPath, shellenv.CommandEnv(expandedPath))
	if err != nil {
		return nil, err
	}
	s.badges.put(branchBadgeKey{repoPath: repoPath, branch: branch},
		branchBadge{pr: pr, asked: asked}, asked.Add(-s.prCacheTTL()))
	return pr, nil
}
