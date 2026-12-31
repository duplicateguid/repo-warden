package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/instructions"
)

const (
	routeSetupPart    = routeInstructionsSetup + "/{id}"
	routeSetupPreview = routeSetupPart + "/preview"
	routeSetupInstall = routeSetupPart + "/install"
	routeSetupStatus  = routeSetupPart + "/status"

	errNoSetupInstall = "this part of the setup is not being installed"
)

// handlePreviewSetup returns what an install of a part of the setup would do.
// The id is the only thing taken from the request, here and below, and it only
// picks one of the fixed parts. A dry run ends with the request.
func (s *Server) handlePreviewSetup(w http.ResponseWriter, r *http.Request) {
	opts, err := s.setupOptions(r.Context())
	if err != nil {
		rejectSetup(w, err)
		return
	}
	preview, err := s.instructions.installer.Preview(r.Context(), opts, chi.URLParam(r, "id"))
	if err != nil {
		rejectSetup(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

// handleInstallSetup starts the install that the user was shown. It goes on when
// the request ends.
func (s *Server) handleInstallSetup(w http.ResponseWriter, r *http.Request) {
	opts, err := s.setupOptions(r.Context())
	if err != nil {
		rejectSetup(w, err)
		return
	}
	install, err := s.instructions.installer.Install(s.setupHost(), opts, chi.URLParam(r, "id"))
	if err != nil {
		rejectSetup(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, install)
}

// handleSetupStatus returns the last install of a part.
func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	install, err := s.instructions.installer.Status(chi.URLParam(r, "id"))
	if err != nil {
		rejectSetup(w, err)
		return
	}
	writeJSON(w, http.StatusOK, install)
}

// handleCancelSetup stops an install. It answers before that has ended.
func (s *Server) handleCancelSetup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.instructions.installer.Cancel(id) {
		writeJSON(w, http.StatusNotFound, errorBody(errNoSetupInstall))
		return
	}
	install, err := s.instructions.installer.Status(id)
	if err != nil {
		rejectSetup(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, install)
}

// setupHost gives an install the server's background work, repository locks and
// report.
func (s *Server) setupHost() instructions.SetupHost {
	return instructions.SetupHost{
		Context: s.changeContext(),
		Go: func(fn func()) bool {
			return s.startBG(func(context.Context) { fn() })
		},
		Hold: s.locks.Acquire,
		Rebuild: func(ctx context.Context) {
			// A failed build is logged where it is built.
			_, _ = s.requestInstructions(s.RepoPaths()).wait(ctx)
		},
	}
}

// rejectSetup writes why nothing was previewed or installed.
func rejectSetup(w http.ResponseWriter, err error) {
	status, msg := http.StatusInternalServerError, errInstructionsSetup+err.Error()
	switch {
	case errors.Is(err, instructions.ErrNoSetupPart):
		status, msg = http.StatusNotFound, err.Error()
	case errors.Is(err, instructions.ErrNotInstallable), errors.Is(err, instructions.ErrSetupBusy),
		errors.Is(err, instructions.ErrNotPreviewed):
		status, msg = http.StatusConflict, err.Error()
	case errors.Is(err, instructions.ErrSetupStopping):
		status, msg = http.StatusServiceUnavailable, err.Error()
	}
	writeJSON(w, status, errorBody(msg))
}
