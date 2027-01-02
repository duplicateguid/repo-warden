package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"

	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/pass"
	"udit.ca/arcanum/internal/instructions/proposal"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	routeInstructionPasses      = routeInstructions + "/passes"
	routeInstructionPassCurrent = routeInstructionPasses + "/current"

	// maxPassRequest bounds the body of a request for a pass.
	maxPassRequest = 4 << 10

	errPassBody   = `the body has to be a kind with one fileId or repoId, and nothing else`
	errPassShort  = "this file is short already: only one of over 500 tokens, or with a Weight finding, is shortened"
	errPassTarget = "this kind of pass works on a file: give its fileId"
	errNoPass     = "no pass is running"

	// shortenOverTokens is the size over which a file is offered to be shortened.
	// A smaller one is only where a Weight finding names it. The dashboard has the
	// same number in src/app/components/instructions/PassActions.tsx.
	shortenOverTokens = 500
)

// passRequest asks for a pass on one target. It carries no text, path or command.
type passRequest struct {
	Kind pass.Kind `json:"kind"`
	// FileID is the file to work on. Every kind there is needs one.
	FileID string `json:"fileId,omitempty"`
	// RepoID is for a pass on a whole repository, of which there is no kind yet.
	RepoID string `json:"repoId,omitempty"`
}

// passResponse is the JSON payload of every route of passes.
type passResponse struct {
	// Pass is the one that runs, or else the last one. It is absent when there has
	// been none since the server started, or the proposal it made was discarded or
	// is gone.
	Pass *pass.Pass `json:"pass,omitempty"`
}

// newPassRunner gives a pass the server's background work, settings and proposals.
func (s *Server) newPassRunner() *pass.Runner {
	return pass.New(pass.Options{
		Go: s.startBG,
		Writable: func(ctx context.Context, file instructions.File) error {
			env, err := s.proposalFiles(ctx)
			if err != nil {
				return err
			}
			return proposal.Writable(env, file.RepoID, file.ID)
		},
		Propose: func(ctx context.Context, draft proposal.Draft) (string, error) {
			env, err := s.proposalFiles(ctx)
			if err != nil {
				return "", err
			}
			made, err := s.proposals.Create(draft, env)
			return made.ID, err
		},
		Model:      s.configuredModel,
		SearchPath: func() string { return absoluteDirs(shellenv.ExpandedPath()) },
		CopilotDir: func() string {
			opts, err := s.instructions.options()
			if err != nil {
				return ""
			}
			return opts.ToolDirs()[instructions.ToolCopilot]
		},
	})
}

// decodePassRequest returns the one target that the body asks for.
func decodePassRequest(w http.ResponseWriter, r *http.Request) (passRequest, error) {
	var req passRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPassRequest))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		return req, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) || (req.FileID == "") == (req.RepoID == "") {
		return req, errors.New(errPassBody)
	}
	return req, nil
}

// handleStartPass starts a pass on the file that the user chose. It goes on when
// the request ends.
func (s *Server) handleStartPass(w http.ResponseWriter, r *http.Request) {
	req, err := decodePassRequest(w, r)
	switch {
	case err != nil:
		writeJSON(w, http.StatusBadRequest, errorBody(errPassBody))
		return
	case req.Kind != pass.KindTighten:
		writeJSON(w, http.StatusBadRequest, errorBody(pass.ErrKind.Error()))
		return
	case req.FileID == "":
		writeJSON(w, http.StatusBadRequest, errorBody(errPassTarget))
		return
	}
	report, err := s.currentInstructions(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errListInstructions+err.Error()))
		return
	}
	file, ok := report.File(req.FileID)
	if !ok {
		writeJSON(w, http.StatusNotFound, errorBody(errInstructionFileNotFound))
		return
	}
	if !offersShorten(report, file) {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody(errPassShort))
		return
	}
	started, err := s.startPass(r.Context(), req.Kind, file, report.ActiveTool)
	if err != nil {
		writeJSON(w, passErrorStatus(err), errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusAccepted, passResponse{Pass: &started})
}

// offersShorten reports whether the file is long enough to be shortened, or is the
// one that a Weight finding names.
func offersShorten(report instructions.Report, file instructions.File) bool {
	return file.Tokens > shortenOverTokens || slices.ContainsFunc(report.Findings, func(f instructions.Finding) bool {
		return f.Kind == instructions.KindWeight && f.FileID == file.ID
	})
}

func passErrorStatus(err error) int {
	switch {
	case errors.Is(err, pass.ErrNotOffered):
		return http.StatusUnprocessableEntity
	case errors.Is(err, pass.ErrBusy), errors.Is(err, pass.ErrNoCLI), errors.Is(err, instructions.ErrChanged),
		errors.Is(err, errAgentSession):
		return http.StatusConflict
	case errors.Is(err, pass.ErrStopping):
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// handleCurrentPass returns the pass that runs, or the last one.
func (s *Server) handleCurrentPass(w http.ResponseWriter, _ *http.Request) {
	var resp passResponse
	if current, ok := s.passes.Current(); ok && !s.forgetPassWithoutProposal(current) {
		resp.Pass = &current
	}
	writeJSON(w, http.StatusOK, resp)
}

// forgetPassWithoutProposal drops a pass, with the agent's output, whose proposal
// was discarded or deleted, and reports whether it did.
func (s *Server) forgetPassWithoutProposal(p pass.Pass) bool {
	if p.ProposalID == "" {
		return false
	}
	made, err := s.proposals.Get(p.ProposalID)
	if !errors.Is(err, proposal.ErrNotFound) && (err != nil || made.Status != proposal.StatusDiscarded) {
		return false
	}
	s.passes.Forget(p.ID)
	return true
}

// forgetPassOf drops the pass that made the proposal, with the agent's output.
func (s *Server) forgetPassOf(proposalID string) {
	if current, ok := s.passes.Current(); ok && current.ProposalID == proposalID {
		s.passes.Forget(current.ID)
	}
}

// handleCancelPass stops the pass that runs. It answers before that has ended.
func (s *Server) handleCancelPass(w http.ResponseWriter, _ *http.Request) {
	stopped, ok := s.passes.Cancel()
	if !ok {
		writeJSON(w, http.StatusNotFound, errorBody(errNoPass))
		return
	}
	writeJSON(w, http.StatusAccepted, passResponse{Pass: &stopped})
}
