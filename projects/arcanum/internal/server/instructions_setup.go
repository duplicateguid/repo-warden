package server

import (
	"context"
	"net/http"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions"
)

const (
	routeInstructionsSetup = routeInstructions + "/setup"

	errInstructionsSetup = "checking the setup failed: "
)

// handleGetInstructionsSetup reports which of the tools that work on instruction
// files are in place. It looks each time, and installs nothing.
func (s *Server) handleGetInstructionsSetup(w http.ResponseWriter, r *http.Request) {
	opts, err := s.setupOptions(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errInstructionsSetup+err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, instructions.Setup(r.Context(), opts))
}

// setupOptions says where the setup is looked for, and which tracked
// repositories are checkouts of the playbook.
func (s *Server) setupOptions(ctx context.Context) (instructions.SetupOptions, error) {
	opts, err := s.instructions.setupOptions()
	if err != nil {
		return opts, err
	}
	s.reloadConfigIfChanged()
	opts.Jobs = s.setupJobRuntime()
	opts.Playbooks = playbookCheckouts(ctx, s.RepoPaths())
	return opts, nil
}

// playbookCheckouts are those of paths whose origin is the playbook's own
// repository. Git is asked only about those that have its install script.
func playbookCheckouts(ctx context.Context, paths []string) (checkouts []string) {
	for _, path := range paths {
		if !instructions.HasPlaybookScript(path) {
			continue
		}
		if url, err := git.GetRemoteURL(ctx, path); err == nil && instructions.IsPlaybookRemote(url) {
			checkouts = append(checkouts, path)
		}
	}
	return checkouts
}
