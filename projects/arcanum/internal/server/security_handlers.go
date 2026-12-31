package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/security"
)

// repoHasGolem reports whether repoPath is a golem-managed repo and can
// therefore run a build step before its security scan. It delegates to
// security.HasGolem so the API, the scanner and the fixer all agree, and so
// this matches the hasGolem flag the UI uses to offer the rebuild toggle.
func (s *Server) repoHasGolem(repoPath string) bool {
	return security.HasGolem(repoPath)
}

// decodeRebuildOption reads an optional {"rebuild": bool} JSON body and
// returns the requested value. An absent field, an empty body, or a
// malformed body all default to true so a manually triggered scan rebuilds
// SBOMs unless the caller explicitly opts out.
func decodeRebuildOption(r *http.Request) bool {
	var req struct {
		Rebuild *bool `json:"rebuild"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Rebuild == nil {
		return true
	}
	return *req.Rebuild
}

func (s *Server) handleGetSecurityResults(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	result, err := s.securityStore.Get(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	if result == nil {
		writeJSON(w, http.StatusNotFound, errorBody("no security scan results"))
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGetSecurityStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	// Check for an active scan first.
	if status := s.securityScanner.Status(id); status != security.StatusIdle {
		writeJSON(w, http.StatusOK, map[string]string{
			jsonKeyStatus: string(status),
			"repoId":      id,
		})
		return
	}

	// Fall back to cached result status.
	_, cachedStatus, err := s.securityStore.GetSummary(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	status := "idle"
	if cachedStatus != nil {
		status = string(*cachedStatus)
	}
	writeJSON(w, http.StatusOK, map[string]string{
		jsonKeyStatus: status,
		"repoId":      id,
	})
}

func (s *Server) handleTriggerSecurityScan(w http.ResponseWriter, r *http.Request) {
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

	rebuild := decodeRebuildOption(r)

	s.securityScanner.ScanAsync(id, repoPath, info.Branch, security.ScanOptions{HasGolem: s.repoHasGolem(repoPath), Rebuild: rebuild})
	writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: statusStarted})
}

func (s *Server) handleTriggerSecurityFix(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	var req struct {
		CVEs    []string `json:"cves"`
		Resume  bool     `json:"resume"`
		Restart bool     `json:"restart"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return
	}

	info, err := s.git.GetRepoInfo(r.Context(), repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	cached, err := s.securityStore.Get(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	var vulns []security.Vulnerability
	if cached != nil {
		vulns = filterVulnsByCVE(cached.Vulnerabilities, req.CVEs)
	}

	// An explicit restart discards the worktree and the state of the last
	// attempt, once its run has ended.
	if req.Restart {
		s.securityFixer.RestartFixAsync(id, repoPath, info.Branch, vulns)
		writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: statusStarted})
		return
	}

	// Check for resumable state (failed fix with worktree still intact).
	if req.Resume {
		s.securityFixer.ResumeFixAsync(id, repoPath, info.Branch, vulns)
		writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: "resumed"})
		return
	}

	// Default: attempt resume if failed state exists, otherwise start fresh.
	existingState, _ := s.securityStore.GetFixState(id)
	if existingState != nil && existingState.Status == security.FixFailed && existingState.WorktreePath != "" {
		s.securityFixer.ResumeFixAsync(id, repoPath, info.Branch, vulns)
		writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: "resumed"})
		return
	}

	// Clear stale persisted fix state and start fresh.
	_ = s.securityStore.DeleteFixState(id)
	s.securityFixer.FixAsync(id, repoPath, info.Branch, vulns)
	writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: statusStarted})
}

func (s *Server) handleSecurityFixStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	setSSEHeaders(w.Header())

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	job := s.securityFixer.FixStatus(id)
	if job == nil {
		sendSSEEvent(w, flusher, sseDone, map[string]string{jsonKeyStatus: "idle"})
		return
	}

	// If the job is already done (e.g. restored from disk), send result immediately.
	if job.IsDone() {
		s.sendFixDoneSSE(w, flusher, job, &fixStatusStreamState{})
		return
	}

	s.streamSecurityFixStatus(r.Context(), w, flusher, id)
}

func setSSEHeaders(header http.Header) {
	header.Set(headerContentType, "text/event-stream")
	header.Set(headerCacheControl, cacheControlNoCache)
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
}

type fixStatusStreamState struct {
	lastStep      int
	lastOutputLen int
}

func (s *Server) streamSecurityFixStatus(ctx context.Context, w http.ResponseWriter, flusher http.Flusher, id string) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	// Send periodic heartbeat comments to keep the SSE connection alive
	// and prevent the client from thinking the service died.
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	state := fixStatusStreamState{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			// SSE comment — keeps connection alive without triggering an event.
			_, _ = fmt.Fprintf(w, ": heartbeat\n\n")
			flusher.Flush()
		case <-ticker.C:
			if s.sendSecurityFixTick(w, flusher, id, &state) {
				return
			}
		}
	}
}

func (s *Server) sendSecurityFixTick(w http.ResponseWriter, flusher http.Flusher, id string, state *fixStatusStreamState) bool {
	current := s.securityFixer.FixStatus(id)
	if current == nil {
		sendSSEEvent(w, flusher, sseDone, map[string]string{jsonKeyStatus: "completed"})
		return true
	}

	s.sendFixOutputSSE(w, flusher, current, state)
	s.sendFixStepSSE(w, flusher, current, state)
	if current.IsDone() {
		s.sendFixDoneSSE(w, flusher, current, state)
		return true
	}
	return false
}

func (s *Server) sendFixOutputSSE(w http.ResponseWriter, flusher http.Flusher, job *security.FixJob, state *fixStatusStreamState) {
	newLines := job.GetOutputSince(state.lastOutputLen)
	for _, line := range newLines {
		sendSSEEvent(w, flusher, sseOutput, map[string]string{jsonKeyLine: line})
	}
	state.lastOutputLen += len(newLines)
}

func (s *Server) sendFixStepSSE(w http.ResponseWriter, flusher http.Flusher, job *security.FixJob, state *fixStatusStreamState) {
	step := job.GetStep()
	if step == state.lastStep {
		return
	}
	sendSSEEvent(w, flusher, "step", job.ToUpdate())
	state.lastStep = step
}

// sendFixDoneSSE emits the terminal SSE event for a completed/failed fix job,
// after the output that state says this connection has not had yet.
func (s *Server) sendFixDoneSSE(w http.ResponseWriter, flusher http.Flusher, job *security.FixJob, state *fixStatusStreamState) {
	s.sendFixOutputSSE(w, flusher, job, state)

	result := map[string]string{
		jsonKeyStatus: string(job.GetStatus()),
	}
	if prURL := job.GetPRURL(); prURL != "" {
		result["prURL"] = prURL
	}
	if errMsg := job.GetError(); errMsg != "" {
		result[jsonKeyError] = errMsg
	}
	sendSSEEvent(w, flusher, sseDone, result)
}

func (s *Server) handleGetSecurityFixState(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	// A fix that is being cleared is neither a live job nor its saved state.
	if s.securityFixer.IsClearing(id) {
		writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: string(security.FixClearing)})
		return
	}

	// Check in-memory state first (live job).
	if job := s.securityFixer.FixStatus(id); job != nil {
		writeJSON(w, http.StatusOK, security.FixJobState{
			RepoID:       id,
			Status:       job.GetStatus(),
			Step:         job.GetStep(),
			Output:       job.GetOutputSince(0),
			PRURL:        job.GetPRURL(),
			Error:        job.GetError(),
			StartedAt:    job.GetStartedAt(),
			UpdatedAt:    time.Now(),
			WorktreePath: job.GetWorktreePath(),
			BranchName:   job.GetBranchName(),
		})
		return
	}

	// Fall back to persisted state on disk.
	state, err := s.securityStore.GetFixState(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	if state == nil {
		writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: "idle"})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// attachStoredState puts on a RepoInfo what is kept on disk about the
// repository: why it cannot be synced, and a summary of its last security scan.
// Every response that sends a RepoInfo calls it, or the dashboard loses that
// state when the response replaces the repository it has.
func (s *Server) attachStoredState(info *git.RepoInfo) {
	s.syncStates.Attach(info)
	summary, status, err := s.securityStore.GetSummary(info.ID)
	if err == nil && summary != nil {
		info.SecuritySummary = summary
		info.SecurityStatus = string(*status)
	} else if scanStatus := s.securityScanner.Status(info.ID); scanStatus != security.StatusIdle {
		info.SecurityStatus = string(scanStatus)
	}
}

// clearFixWait is how long a request to clear a fix waits for its run to stop.
// A run that takes longer is cleared after the answer.
const clearFixWait = 20 * time.Second

func (s *Server) handleClearFixState(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	// An explicit reset: the worktree goes too. A run that was cancelled just
	// now is waited for, since it still works there and saves its state.
	ctx, cancel := context.WithTimeout(r.Context(), clearFixWait)
	defer cancel()
	answerClearFix(w, s.securityFixer.ClearFix(ctx, id))
}

// answerClearFix answers a request to clear a fix with what ClearFix returned.
// Only a clear that outlasted the wait is under way; any other error is a
// refusal.
func answerClearFix(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: "cleared"})
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		writeJSON(w, http.StatusAccepted, map[string]string{jsonKeyStatus: string(security.FixClearing), "detail": err.Error()})
	default:
		writeJSON(w, http.StatusConflict, errorBody(err.Error()))
	}
}

func (s *Server) handleCancelSecurityFix(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	if s.securityFixer.Cancel(id) {
		writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: "cancelled"})
	} else {
		writeJSON(w, http.StatusOK, map[string]string{jsonKeyStatus: "no_active_fix"})
	}
}

// filterVulnsByCVE returns only vulnerabilities whose CVE matches one of the requested IDs.
func filterVulnsByCVE(vulns []security.Vulnerability, cves []string) []security.Vulnerability {
	if len(cves) == 0 {
		return vulns
	}
	wanted := make(map[string]struct{}, len(cves))
	for _, c := range cves {
		wanted[c] = struct{}{}
	}
	var filtered []security.Vulnerability
	for _, v := range vulns {
		_, ok := wanted[v.CVE]
		if ok {
			filtered = append(filtered, v)
		}
	}
	return filtered
}
