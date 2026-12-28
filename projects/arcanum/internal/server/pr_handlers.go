package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	gh "udit.ca/arcanum/internal/github"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	actionAutoApprove  = "auto-approve"
	actionAutoComplete = "auto-complete"
	ghReadTimeout      = 30 * time.Second
)

// ghReadContext does not end with a request, since what gh finds is cached.
func (s *Server) ghReadContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(s.workContext(), ghReadTimeout)
}

// prListResponse is the response shape for GET /api/prs.
type prListResponse struct {
	PRs          []prItem `json:"prs"`
	TrackedRepos []string `json:"trackedRepos"`
}

type prItem struct {
	gh.SearchPRInfo
	IsTracked bool `json:"isTracked"`
}

// prCacheTTL is how long the cached pull request list stays fresh.
func (s *Server) prCacheTTL() time.Duration {
	var ttlMinutes int
	s.readConfig(func() { ttlMinutes = s.cfg.PRCacheTTLMinutes })
	if ttlMinutes <= 0 {
		ttlMinutes = config.DefaultPRCacheTTLMinutes
	}
	return time.Duration(ttlMinutes) * time.Minute
}

func (s *Server) handleListPRs(w http.ResponseWriter, r *http.Request) {
	forceRefresh := r.URL.Query().Get("refresh") == "true"

	ttl := s.prCacheTTL()

	s.prCacheMu.RLock()
	cached := s.prCache
	cacheAge := time.Since(s.prCacheTime)
	isStale := cacheAge > ttl || cached == nil
	s.prCacheMu.RUnlock()

	// If we have cached data and it's not a forced refresh, return it immediately
	// and trigger background refresh if stale.
	if cached != nil && !forceRefresh {
		if isStale {
			s.triggerPRRefresh()
		}
		trackedRepos := s.buildTrackedRepoSet(r.Context())
		writeJSON(w, http.StatusOK, prListResponse{
			PRs:          cached,
			TrackedRepos: mapKeys(trackedRepos),
		})
		return
	}

	// No cache or forced refresh — do synchronous fetch.
	items, err := s.fetchPRs()
	if err != nil {
		status := http.StatusInternalServerError
		if err.Error() == errGHNotFound {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, errorBody(err.Error()))
		return
	}

	trackedRepos := s.buildTrackedRepoSet(r.Context())
	writeJSON(w, http.StatusOK, prListResponse{
		PRs:          items,
		TrackedRepos: mapKeys(trackedRepos),
	})
}

func (s *Server) fetchPRs() ([]prItem, error) {
	expandedPath := shellenv.ExpandedPath()
	ghPath, err := lookPathFn("gh", expandedPath)
	if err != nil {
		return nil, fmt.Errorf(errGHNotFound)
	}

	env := shellenv.CommandEnv(expandedPath)
	ctx, cancel := s.ghReadContext()
	defer cancel()
	prs, err := gh.SearchAssignedPRs(ctx, ghPath, env)
	if err != nil {
		return nil, err
	}

	// The result is cached, so it does not depend on one request, nor on what
	// the search left of its deadline.
	trackedRepos := s.buildTrackedRepoSet(s.workContext())

	items := make([]prItem, 0, len(prs))
	for _, pr := range prs {
		items = append(items, prItem{
			SearchPRInfo: pr,
			IsTracked:    trackedRepos[pr.RepoFullName],
		})
	}

	// Update cache
	s.prCacheMu.Lock()
	s.prCache = items
	s.prCacheTime = time.Now()
	s.prCacheMu.Unlock()

	return items, nil
}

func (s *Server) triggerPRRefresh() {
	s.prCacheMu.Lock()
	if s.prRefreshing {
		s.prCacheMu.Unlock()
		return
	}
	s.prRefreshing = true
	s.prCacheMu.Unlock()

	refreshed := func() {
		s.prCacheMu.Lock()
		s.prRefreshing = false
		s.prCacheMu.Unlock()
	}
	started := s.startBG(func(context.Context) {
		defer refreshed()
		_, err := s.fetchPRs()
		if err != nil {
			return
		}
		// Signal connected clients that the PR cache changed so an open PR
		// pane can live-refresh. Silent: it is not a user-facing notification.
		notification.PublishIfBus(s.eventBus, notification.New(
			notification.EventPRRefreshComplete,
			notification.SeverityInfo,
			"PR list refreshed",
			notification.AsSilent(),
		))
	})
	if !started {
		refreshed()
	}
}

// bulkPRActionRequest is the request body for POST /api/prs/bulk-action.
type bulkPRActionRequest struct {
	Action string            `json:"action"`
	PRs    []gh.BulkPRTarget `json:"prs"`
}

// bulkPRActionResponse reports per-PR success/failure.
type bulkPRActionResponse struct {
	Results []bulkResult `json:"results"`
}

type bulkResult struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

func (s *Server) handleBulkPRAction(w http.ResponseWriter, r *http.Request) {
	var req bulkPRActionRequest
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return
	}

	if len(req.PRs) == 0 {
		writeJSON(w, http.StatusBadRequest, errorBody("no PRs specified"))
		return
	}

	if req.Action != actionAutoApprove && req.Action != actionAutoComplete {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid action: must be 'auto-approve' or 'auto-complete'"))
		return
	}

	expandedPath := shellenv.ExpandedPath()
	ghPath, err := lookPathFn("gh", expandedPath)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errorBody(errGHNotFound))
		return
	}

	env := shellenv.CommandEnv(expandedPath)

	// The request's own context, so a client that gives up stops the bulk run
	// rather than leaving it to finish approving PRs nobody is waiting on.
	ctx := r.Context()

	var resultMap map[string]error
	switch req.Action {
	case actionAutoApprove:
		resultMap = gh.BulkApprove(ctx, ghPath, env, req.PRs)
	case actionAutoComplete:
		resultMap = gh.BulkAutoMerge(ctx, ghPath, env, req.PRs)
	}

	results := make([]bulkResult, 0, len(req.PRs))
	for _, pr := range req.PRs {
		key := pr.Repo + "#" + strconv.Itoa(pr.Number)
		err := resultMap[key]
		br := bulkResult{
			Repo:   pr.Repo,
			Number: pr.Number,
			OK:     err == nil,
		}
		if err != nil {
			br.Error = err.Error()
		}
		results = append(results, br)
	}

	writeJSON(w, http.StatusOK, bulkPRActionResponse{Results: results})
}

// buildTrackedRepoSet returns a map of "owner/repo" → true for all tracked GitHub repos.
func (s *Server) buildTrackedRepoSet(ctx context.Context) map[string]bool {
	tracked := make(map[string]bool)
	for _, repoPath := range s.RepoPaths() {
		fullName := git.GetRepoFullName(ctx, repoPath)
		if fullName != "" {
			tracked[fullName] = true
		}
	}
	return tracked
}

func mapKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// extractRepoFullName extracts "owner/repo" from a GitHub remote URL.
func extractRepoFullName(remoteURL string) string { return git.GitHubFullName(remoteURL) }

func (s *Server) handleRepoPR(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	info, err := s.git.GetRepoInfo(r.Context(), repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	if !info.IsGitHub {
		writeJSON(w, http.StatusOK, map[string]interface{}{"pr": nil})
		return
	}

	expandedPath := shellenv.ExpandedPath()
	ghPath, err := lookPathFn("gh", expandedPath)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errorBody(errGHNotFound))
		return
	}

	env := shellenv.CommandEnv(expandedPath)
	branch := r.URL.Query().Get("branch")
	if branch == "" {
		branch = info.Branch
	}
	ctx, cancel := s.ghReadContext()
	defer cancel()
	pr, err := gh.GetPRForBranch(ctx, repoPath, branch, ghPath, env)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	if pr == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{"pr": nil})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"pr": pr})
}
