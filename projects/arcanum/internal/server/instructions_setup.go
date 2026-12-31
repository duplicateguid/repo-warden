package server

import (
	"net/http"

	"udit.ca/arcanum/internal/instructions"
)

const (
	routeInstructionsSetup = routeInstructions + "/setup"

	errInstructionsSetup = "checking the setup failed: "
)

// handleGetInstructionsSetup reports which of the tools that work on instruction
// files are in place. It looks each time, and installs nothing.
func (s *Server) handleGetInstructionsSetup(w http.ResponseWriter, r *http.Request) {
	opts, err := s.instructions.setupOptions()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errInstructionsSetup+err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, instructions.Setup(r.Context(), opts))
}
