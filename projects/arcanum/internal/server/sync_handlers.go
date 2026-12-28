package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/repolock"
)

func (s *Server) handleRefreshStatus(w http.ResponseWriter, r *http.Request) {
	// The dashboard polls this, so an edit of the file reaches the schedule even
	// while no run is due.
	s.reloadConfigIfChanged()
	var interval int
	s.readConfig(func() { interval = s.cfg.RefreshInterval })
	resp := map[string]any{
		"enabled":  interval > 0,
		"interval": interval,
	}

	if s.scheduler != nil {
		last := s.scheduler.LastRefreshed()
		resp["running"] = s.scheduler.IsRunning()
		if !last.IsZero() {
			resp["lastRefreshed"] = last.Format(time.RFC3339)
		}
		if result := s.scheduler.LastResult(); result != nil {
			resp["lastResult"] = result
		}
	} else {
		resp["running"] = false
	}

	writeJSON(w, http.StatusOK, resp)
}

// syncRepo syncs one repository for a request over many. One that is being
// changed already is skipped, and the result says so. So is one that the request
// gets to when the server is about to stop.
func (s *Server) syncRepo(r *http.Request, repoPath string) (*git.SyncResult, error) {
	result, err := s.syncHeld(r, repoPath, func(context.Context) {})
	if errors.Is(err, repolock.ErrBusy) || errors.Is(err, repolock.ErrClosed) {
		return notStarted(err), nil
	}
	return result, err
}

// notStarted is the result of a sync that did not start because of err.
func notStarted(err error) *git.SyncResult {
	return &git.SyncResult{Status: git.SyncStatusSkipped, Detail: err.Error(), Busy: true}
}

// syncHeld syncs one repository, and notifies the user when it leaves their
// uncommitted changes in a stash. Every sync the server is asked for goes
// through it; the scheduler does the same for its own. A sync without an error
// is followed by read, with the repository still held. See whileHeld for the
// errors, and for what the end of the request does.
func (s *Server) syncHeld(r *http.Request, repoPath string, read func(ctx context.Context)) (*git.SyncResult, error) {
	var result *git.SyncResult
	err := s.whileHeld(r, repoPath, func(ctx context.Context) (err error) {
		if result, err = s.git.SyncRepo(ctx, repoPath); err != nil {
			return err
		}
		reading, cancel := afterChange(ctx)
		defer cancel()
		read(reading)
		return nil
	})
	if err == nil && result != nil && result.Status == git.SyncStatusUnrestored {
		notification.PublishIfBus(s.eventBus, notification.Unrestored(git.PathToID(repoPath), filepath.Base(repoPath), result.Detail))
	}
	return result, err
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	repoPaths := s.RepoPaths()
	if len(repoPaths) == 0 {
		writeJSON(w, http.StatusBadRequest, errorBody("no repos tracked"))
		return
	}

	type repoSyncEntry struct {
		RepoID string          `json:"repoId"`
		Name   string          `json:"name"`
		Result *git.SyncResult `json:"result"`
		Error  string          `json:"error,omitempty"`
	}

	results := make([]repoSyncEntry, 0, len(repoPaths))
	var updatedPaths []string
	totalSynced, totalCleaned, totalSkipped, totalErrors := 0, 0, 0, 0

	for _, repoPath := range repoPaths {
		entry := repoSyncEntry{
			RepoID: git.PathToID(repoPath),
			Name:   filepath.Base(repoPath),
		}
		if s.IsAutoSyncExcluded(entry.RepoID) {
			entry.Result = excludedSyncResult()
			totalSkipped++
			results = append(results, entry)
			continue
		}
		result, err := s.syncRepo(r, repoPath)
		entry.Result = result
		if err != nil {
			entry.Error = err.Error()
			totalErrors++
		} else if result != nil {
			switch result.Status {
			case git.SyncStatusSynced:
				totalSynced++
				updatedPaths = append(updatedPaths, repoPath)
			case git.SyncStatusCleaned:
				totalCleaned++
				updatedPaths = append(updatedPaths, repoPath)
			case git.SyncStatusSkipped:
				totalSkipped++
			case git.SyncStatusFailed, git.SyncStatusUnrestored:
				totalErrors++
			}
		}
		results = append(results, entry)
	}

	// Update scheduler state so the UI reflects the manual trigger.
	if s.scheduler != nil {
		summary := &refresh.Summary{
			TotalRepos:    len(repoPaths),
			TotalUpdated:  totalSynced + totalCleaned,
			TotalSkipped:  totalSkipped,
			TotalErrors:   totalErrors,
			TotalUpToDate: len(repoPaths) - totalSynced - totalCleaned - totalSkipped - totalErrors,
			FinishedAt:    time.Now(),
		}
		s.scheduler.SetLastResult(summary)
	}

	// Emit notification for manual sync completion.
	sev := notification.SeveritySuccess
	if totalErrors > 0 {
		sev = notification.SeverityWarning
	}
	notification.PublishIfBus(s.eventBus, notification.New(
		notification.EventRefreshComplete,
		sev,
		fmt.Sprintf("Sync complete: %d synced, %d cleaned, %d skipped, %d errors across %d repos",
			totalSynced, totalCleaned, totalSkipped, totalErrors, len(repoPaths)),
	))

	writeJSON(w, http.StatusOK, results)

	// Re-detect ecosystems after sync; only security-scan repos that changed.
	s.detectEcosystemsAsync(repoPaths, updatedPaths)
}

func (s *Server) handleRepoSync(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	var info *git.RepoInfo
	var infoErr error
	read := func(ctx context.Context) { info, infoErr = s.git.GetRepoInfo(ctx, repoPath) }
	result, err := s.syncHeld(r, repoPath, read)
	if errors.Is(err, repolock.ErrBusy) {
		result, err = notStarted(err), nil
		read(r.Context())
	}
	if err != nil {
		writeChangeError(w, err)
		return
	}

	type syncResponse struct {
		Result *git.SyncResult `json:"result"`
		Repo   *git.RepoInfo   `json:"repo"`
	}
	// The sync itself is done either way, so a failure here must not skip the
	// follow-up detection below.
	if infoErr != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("sync finished, but "+errReadRepoState+infoErr.Error()))
	} else {
		writeJSON(w, http.StatusOK, syncResponse{Result: result, Repo: info})
	}

	// Only run ecosystem detection + security scans for this single repo if it changed.
	if result != nil && (result.Status == git.SyncStatusSynced || result.Status == git.SyncStatusCleaned) {
		s.detectEcosystemsAsync([]string{repoPath}, []string{repoPath})
	}
}

// excludedSyncResult is the result reported for a repo skipped by a bulk sync
// because it is excluded from auto-sync.
func excludedSyncResult() *git.SyncResult {
	return &git.SyncResult{Status: git.SyncStatusSkipped, Detail: config.AutoSyncExcludedDetail}
}

type repoSyncResult struct {
	RepoID string          `json:"repoId"`
	Name   string          `json:"name"`
	Result *git.SyncResult `json:"result"`
	Error  string          `json:"error,omitempty"`
}

func (s *Server) handleSyncAll(w http.ResponseWriter, r *http.Request) {
	syncPaths := s.RepoPaths()
	results := s.syncAllRepos(r, syncPaths)

	writeJSON(w, http.StatusOK, results)

	// Re-detect ecosystems after sync; only security-scan repos that changed.
	s.detectEcosystemsAsync(syncPaths, changedSyncPaths(results, syncPaths))
}

// syncAllRepos syncs every configured repo and returns a per-repo result,
// capturing any error inline rather than aborting the whole batch.
func (s *Server) syncAllRepos(r *http.Request, syncPaths []string) []repoSyncResult {
	ctx := s.changeContext()
	results := make([]repoSyncResult, 0, len(syncPaths))
	for _, repoPath := range syncPaths {
		if id := git.PathToID(repoPath); s.IsAutoSyncExcluded(id) {
			results = append(results, repoSyncResult{
				RepoID: id,
				Name:   filepath.Base(repoPath),
				Result: excludedSyncResult(),
			})
			continue
		}
		info, err := s.git.GetRepoInfo(ctx, repoPath)
		if err != nil {
			entry := repoSyncResult{RepoID: git.PathToID(repoPath), Name: filepath.Base(repoPath)}
			if s.locks.Closed() { // the read failed because the server is stopping
				entry.Result = notStarted(repolock.ErrClosed)
			} else {
				entry.Error = err.Error()
			}
			results = append(results, entry)
			continue
		}

		result, err := s.syncRepo(r, repoPath)
		entry := repoSyncResult{
			RepoID: info.ID,
			Name:   info.Name,
			Result: result,
		}
		if err != nil {
			entry.Error = err.Error()
		}
		results = append(results, entry)
	}
	return results
}

// changedSyncPaths returns the repo paths whose sync actually changed the
// working tree (synced or cleaned), for triggering follow-up security scans.
func changedSyncPaths(results []repoSyncResult, syncPaths []string) []string {
	var updatedPaths []string
	for _, entry := range results {
		if entry.Result == nil {
			continue
		}
		if entry.Result.Status != git.SyncStatusSynced && entry.Result.Status != git.SyncStatusCleaned {
			continue
		}
		for _, rp := range syncPaths {
			if git.PathToID(rp) == entry.RepoID {
				updatedPaths = append(updatedPaths, rp)
				break
			}
		}
	}
	return updatedPaths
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

	// Detect ecosystems and trigger security scans only for updated repos.
	s.detectEcosystemsAsync(updatedPaths, updatedPaths)

	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}
