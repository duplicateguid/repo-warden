package server

import (
	"context"
	"errors"
	"net/http"

	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/updater"
)

var (
	fetchReleaseBody = updater.FetchReleaseBody
	forceUpdate      = updater.ForceUpdate
)

// errInAppUpdateUnsupported is what the update endpoint answers where the server
// cannot restart into a new binary.
const errInAppUpdateUnsupported = "arcanum cannot update itself on this operating system: run `arc update` in a terminal, then restart arcanum"

// versionResponse is the JSON payload for GET /api/version: the running server.
type versionResponse struct {
	Version string `json:"version"`
	// Capabilities is absent from a server older than 1.10.0, which a dashboard
	// kept open can meet: treat every feature as supported then.
	Capabilities platform.Capabilities `json:"capabilities" ts:",optional"`
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, versionResponse{Version: s.version, Capabilities: s.capabilities})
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
	if !s.capabilities.InAppUpdate {
		writeJSON(w, http.StatusConflict, errorBody(errInAppUpdateUnsupported))
		return
	}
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
