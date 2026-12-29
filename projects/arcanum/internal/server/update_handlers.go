package server

import (
	"context"
	"errors"
	"net/http"

	"udit.ca/arcanum/internal/updater"
)

var (
	fetchReleaseBody = updater.FetchReleaseBody
	forceUpdate      = updater.ForceUpdate
)

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"version": s.version, "capabilities": s.capabilities})
}

func (s *Server) handleVersionChangelog(w http.ResponseWriter, r *http.Request) {
	tag := r.URL.Query().Get("tag")
	if tag == "" {
		tag = s.version
	}
	body, err := fetchReleaseBody(r.Context(), tag)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"body": body})
}

func (s *Server) handleForceUpdate(w http.ResponseWriter, r *http.Request) {
	newTag, err := forceUpdate(s.changeContext(), s.version)
	if err != nil && !errors.Is(err, updater.ErrUpdateApplied) {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	if newTag == "" {
		writeJSON(w, http.StatusOK, map[string]string{"status": "up_to_date", "version": s.version})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated", "version": newTag})
	// Off the request goroutine: the hook waits before restarting the daemon,
	// and this response has to reach the client first.
	if s.onUpdateApplied != nil {
		s.startBG(func(context.Context) { s.onUpdateApplied(newTag) })
	}
}
