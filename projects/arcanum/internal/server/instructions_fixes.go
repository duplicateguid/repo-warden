package server

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/instructions/proposal"
)

const (
	routeInstructionFix = routeInstructions + "/findings/{id}/fix"

	errFixKind = `the body has to be {"fix": "remove"} or {"fix": "migrate"}`
)

// fixFindingRequest is the body of the request for a fix with no agent. It
// names no file and carries no text.
type fixFindingRequest struct {
	Fix proposal.FixKind `json:"fix"`
}

// fixFindingResponse names the proposal that was made.
type fixFindingResponse struct {
	ProposalID string `json:"proposalId"`
}

// requestedFix is the fix that the body asks for, and nothing else.
func requestedFix(body []byte) (proposal.FixKind, bool) {
	for _, kind := range []proposal.FixKind{proposal.FixRemove, proposal.FixMigrate} {
		if isRequest(body, fixFindingRequest{Fix: kind}) {
			return kind, true
		}
	}
	return "", false
}

// handleFixInstructionFinding proposes the fix of a finding. Nothing is written
// to an instruction file until the proposal is applied.
func (s *Server) handleFixInstructionFinding(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxProposalRequest))
	kind, ok := requestedFix(body)
	if err != nil || !ok {
		writeJSON(w, http.StatusBadRequest, errorBody(errFixKind))
		return
	}
	s.withProposalEnv(w, r, func(env proposal.Env) {
		id := chi.URLParam(r, "id")
		if s.agentAtWorkOnFinding(env.Report, id) {
			writeProposalError(w, errAgentSession)
			return
		}
		made, err := s.proposals.Fix(id, kind, env)
		if err != nil {
			writeProposalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, fixFindingResponse{ProposalID: made.ID})
	})
}
