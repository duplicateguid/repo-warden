package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/repolock"
)

// refreshStatusResponse is the JSON payload for GET /api/refresh-status.
type refreshStatusResponse struct {
	// Enabled is false when the interval is 0.
	Enabled bool `json:"enabled"`
	// Interval is the time between two runs, in minutes.
	Interval int  `json:"interval"`
	Running  bool `json:"running"`
	// LastRefreshed is absent until a run has finished.
	LastRefreshed string           `json:"lastRefreshed,omitempty"`
	LastResult    *refresh.Summary `json:"lastResult,omitempty"`
}

// syncResponse is the JSON payload for POST /api/repos/{id}/sync.
type syncResponse struct {
	Result *git.SyncResult `json:"result" ts:"SyncResult"`
	Repo   *git.RepoInfo   `json:"repo" ts:"RepoInfo"`
}

func (s *Server) handleRefreshStatus(w http.ResponseWriter, r *http.Request) {
	// The dashboard polls this, so an edit of the file reaches the schedule even
	// while no run is due.
	s.reloadConfigIfChanged()
	var interval int
	s.readConfig(func() { interval = s.cfg.RefreshInterval })
	resp := refreshStatusResponse{Enabled: interval > 0, Interval: interval}

	if s.scheduler != nil {
		last := s.scheduler.LastRefreshed()
		resp.Running = s.scheduler.IsRunning()
		if !last.IsZero() {
			resp.LastRefreshed = last.Format(time.RFC3339)
		}
		resp.LastResult = s.scheduler.LastResult()
	}

	writeJSON(w, http.StatusOK, resp)
}

// syncHeld syncs one repository, for every sync the server is asked for. A sync
// without an error is followed by read, with the repository still held. waiting
// is for the wait until another worktree of the repository is done; once the sync
// runs, only the end of the server stops it. See whileHeld for the errors.
// retry is that of assistedSync.
func (s *Server) syncHeld(waiting context.Context, repoPath string, retry bool, read func(ctx context.Context)) (*git.SyncResult, error) {
	return refresh.SyncHeld(waiting, s.locks, s.eventBus, s.syncStates, repoPath, func() (*git.SyncResult, error) {
		ctx := s.changeContext()
		result, err := s.assistedSync(ctx, repoPath, s.git.SyncRepo, retry)
		if err != nil {
			return nil, err
		}
		reading, cancel := afterChange(ctx)
		defer cancel()
		read(reading)
		return result, nil
	})
}

// syncAll syncs every one of repoPaths that is not excluded from auto-sync. It
// does not end with the request, not even for a worktree that still waits for
// another one of its repository. One that it gets to when the server is about to
// stop is skipped.
func (s *Server) syncAll(repoPaths []string) []refresh.SyncedRepo {
	excluded := func(repoPath string) bool { return s.IsAutoSyncExcluded(git.PathToID(repoPath)) }
	return refresh.SyncAll(repoPaths, excluded, func(repoPath string) (*git.SyncResult, error) {
		return s.syncHeld(s.changeContext(), repoPath, false, func(context.Context) {})
	})
}

// repoSyncResult is the answer of a bulk sync for one repository.
type repoSyncResult struct {
	RepoID string          `json:"repoId"`
	Name   string          `json:"name"`
	Result *git.SyncResult `json:"result"`
	Error  string          `json:"error,omitempty"`
}

func repoSyncResults(synced []refresh.SyncedRepo) []repoSyncResult {
	results := make([]repoSyncResult, len(synced))
	for i, repo := range synced {
		results[i] = repoSyncResult{RepoID: git.PathToID(repo.Path), Name: filepath.Base(repo.Path), Result: repo.Result}
		if repo.Err != nil {
			results[i].Error = repo.Err.Error()
		}
	}
	return results
}

func (s *Server) handleRefresh(w http.ResponseWriter, _ *http.Request) {
	repoPaths := s.RepoPaths()
	if len(repoPaths) == 0 {
		writeJSON(w, http.StatusBadRequest, errorBody("no repos tracked"))
		return
	}

	synced := s.syncAll(repoPaths)

	// Update scheduler state so the UI reflects the manual trigger.
	summary := refresh.SummarizeSyncs(synced)
	if s.scheduler != nil {
		s.scheduler.SetLastResult(summary)
	}
	s.publishSyncComplete(synced, summary)

	writeJSON(w, http.StatusOK, repoSyncResults(synced))
	s.followSyncs(repoPaths, refresh.ChangedPaths(synced))
}

// publishSyncComplete notifies the user of the end of a sync they asked for.
func (s *Server) publishSyncComplete(synced []refresh.SyncedRepo, summary *refresh.Summary) {
	cleaned := 0
	for _, repo := range synced {
		if repo.Result != nil && repo.Result.Status == git.SyncStatusCleaned {
			cleaned++
		}
	}
	severity := notification.SeveritySuccess
	if summary.TotalErrors > 0 {
		severity = notification.SeverityWarning
	}
	notification.PublishIfBus(s.eventBus, notification.New(
		notification.EventRefreshComplete,
		severity,
		fmt.Sprintf("Sync complete: %d synced, %d cleaned, %d unchanged, %d skipped, %d errors across %d repos",
			summary.TotalUpdated-cleaned, cleaned, summary.TotalUpToDate, summary.TotalSkipped, summary.TotalErrors, summary.TotalRepos),
	))
}

// repoSyncRequest is the JSON body of POST /api/repos/{id}/sync, which may be
// left out.
type repoSyncRequest struct {
	// RetryRebase hands a conflict to an agent again after one failed at it. It
	// does something only with assisted_rebase on.
	RetryRebase bool `json:"retryRebase" ts:",optional"`
}

func (s *Server) handleRepoSync(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	var body repoSyncRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return
	}

	var info *git.RepoInfo
	var infoErr error
	read := func(ctx context.Context) { info, infoErr = s.git.GetRepoInfo(ctx, repoPath) }
	result, err := s.syncHeld(r.Context(), repoPath, body.RetryRebase, read)
	if errors.Is(err, repolock.ErrBusy) {
		result, err = refresh.NotStarted(err), nil
		read(r.Context())
	}
	if err != nil {
		writeChangeError(w, err)
		return
	}

	// The sync itself is done either way, so a failure here must not skip the
	// follow-up detection below.
	if infoErr != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("sync finished, but "+errReadRepoState+infoErr.Error()))
	} else {
		s.attachStoredState(info)
		writeJSON(w, http.StatusOK, syncResponse{Result: result, Repo: info})
	}

	switch {
	case result == nil:
	case result.Changed:
		s.followSyncs([]string{repoPath}, []string{repoPath})
	case result.Status == git.SyncStatusUnchanged:
		s.followSyncs([]string{repoPath}, nil)
	}
}

func (s *Server) handleSyncAll(w http.ResponseWriter, _ *http.Request) {
	repoPaths := s.RepoPaths()
	synced := s.syncAll(repoPaths)

	writeJSON(w, http.StatusOK, repoSyncResults(synced))
	s.followSyncs(repoPaths, refresh.ChangedPaths(synced))
}

func (s *Server) handlePostSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UpdatedRepoIDs []string `json:"updatedRepoIds"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid body"))
		return
	}

	// Resolve updated repo IDs to paths.
	updatedPaths := make([]string, 0, len(req.UpdatedRepoIDs))
	for _, id := range req.UpdatedRepoIDs {
		if p := s.findRepoByID(id); p != "" {
			updatedPaths = append(updatedPaths, p)
		}
	}

	if len(updatedPaths) == 0 {
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
		return
	}

	s.followSyncs(updatedPaths, updatedPaths)

	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}
