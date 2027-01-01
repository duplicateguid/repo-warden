package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/proposal"
	"udit.ca/arcanum/internal/repolock"
)

const (
	routeInstructionProposals = routeInstructions + "/proposals"
	routeInstructionProposal  = routeInstructionProposals + "/{id}"
	routeInstructionDropped   = routeInstructionProposals + "/dropped/{id}"

	// maxProposalRequest bounds the body of a request about a proposal.
	maxProposalRequest = 1 << 10

	errProposalMode = `the body has to be {"mode": "write"}`
	errProposals    = "instructions: proposals that cannot be read: "
)

// proposalWriteMode is how an approved proposal is applied.
type proposalWriteMode string

// proposalWrite writes the files in place, and leaves those of a repository
// uncommitted in its checkout. There is no other mode.
const proposalWrite proposalWriteMode = "write"

// applyProposalRequest is the body of the request that approves a proposal. It
// names no file and carries no text: those are the stored proposal's.
type applyProposalRequest struct {
	Mode proposalWriteMode `json:"mode"`
}

// proposalListResponse lists the drafts that wait and what was written, newest
// first. Previews of fixes, and what was undone, are not in it.
type proposalListResponse struct {
	Proposals []proposal.Summary `json:"proposals"`
	// UndoLost are the last proposals that were deleted to make room while their
	// writes could be undone, the last one first. It is empty when none was.
	UndoLost []proposal.LostUndo `json:"undoLost"`
	// Dropped are the agents' drafts that were deleted because their files changed,
	// the last one first, until the user dismisses them.
	Dropped []proposal.Dropped `json:"dropped"`
	// AgentRepoIDs are the repositories that an agent session works in. Until it
	// ends nothing is proposed, applied or undone in them.
	AgentRepoIDs []string `json:"agentRepoIds"`
}

// proposalEnv is what a proposal's files are checked with in the request r: the
// current report, and the lock of the repository that is written in, which is not to
// be had while an agent session works there.
func (s *Server) proposalEnv(r *http.Request) (proposal.Env, error) {
	env, err := s.proposalFiles(r.Context())
	env.Hold = func(repoPath string, change func() error) error {
		return s.whileHeld(r, repoPath, func(context.Context) error {
			if s.agentAtWork(repoPath) {
				return errAgentSession
			}
			return change()
		})
	}
	return env, err
}

// proposalFiles is proposalEnv without the lock, for what writes nothing but the
// proposal.
func (s *Server) proposalFiles(ctx context.Context) (proposal.Env, error) {
	opts, err := s.instructions.options()
	if err != nil {
		return proposal.Env{}, err
	}
	report, err := s.currentInstructions(ctx)
	if err != nil {
		return proposal.Env{}, err
	}
	return s.proposalEnvOf(report, opts), nil
}

func (s *Server) proposalEnvOf(report instructions.Report, opts instructions.Options) proposal.Env {
	return proposal.Env{
		Report: report, Home: opts.Home, ToolDirs: opts.ToolDirs(),
		Rebuild: func() { s.requestInstructions(s.RepoPaths()) },
	}
}

// tidyProposals deletes the drafts that the files of a new report no longer allow.
func (s *Server) tidyProposals(report instructions.Report, opts instructions.Options) {
	if err := s.proposals.Tidy(s.proposalEnvOf(report, opts)); err != nil {
		s.logf("%s%v\n", errProposals, err)
	}
}

// withProposalEnv runs handle with the request's proposalEnv, or answers that there
// is none.
func (s *Server) withProposalEnv(w http.ResponseWriter, r *http.Request, handle func(env proposal.Env)) {
	env, err := s.proposalEnv(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errListInstructions+err.Error()))
		return
	}
	handle(env)
}

// handleListProposals lists the proposals, and those whose undo was lost. What
// cannot be read is logged.
func (s *Server) handleListProposals(w http.ResponseWriter, r *http.Request) {
	s.withProposalEnv(w, r, func(env proposal.Env) {
		list, err := s.proposals.List(env)
		if err != nil {
			s.logf("%s%v\n", errProposals, err)
		}
		lost, err := s.proposals.UndoLost(env)
		if err != nil {
			s.logf("%s%v\n", errProposals, err)
		}
		dropped, err := s.proposals.Dropped(env)
		if err != nil {
			s.logf("%s%v\n", errProposals, err)
		}
		writeJSON(w, http.StatusOK, proposalListResponse{
			Proposals: list, UndoLost: lost, Dropped: dropped, AgentRepoIDs: s.agents.repoIDs(),
		})
	})
}

// handleDismissDropped forgets the notice of a deleted draft.
func (s *Server) handleDismissDropped(w http.ResponseWriter, r *http.Request) {
	if err := s.proposals.DismissDropped(chi.URLParam(r, "id")); err != nil {
		writeProposalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGetProposal returns one proposal with its diffs and risks.
func (s *Server) handleGetProposal(w http.ResponseWriter, r *http.Request) {
	s.changeProposal(w, r, func(string, proposal.Env) error { return nil })
}

// approves reports whether the body is that of a request to apply a proposal, and
// nothing else. It is compared as it is written, since decoding it would take a
// key in another case, or one that comes twice, for the one it knows.
func approves(body []byte) bool {
	return isRequest(body, applyProposalRequest{Mode: proposalWrite})
}

// isRequest reports whether body is exactly the request want, white space
// aside.
func isRequest(body []byte, want any) bool {
	wanted, err := json.Marshal(want)
	var got bytes.Buffer
	return err == nil && json.Compact(&got, body) == nil && bytes.Equal(got.Bytes(), wanted)
}

// handleApplyProposal writes the files of a proposal the user approved.
func (s *Server) handleApplyProposal(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxProposalRequest))
	if err != nil || !approves(body) {
		writeJSON(w, http.StatusBadRequest, errorBody(errProposalMode))
		return
	}
	s.changeProposal(w, r, func(id string, env proposal.Env) error {
		_, err := s.proposals.Apply(id, env)
		return err
	})
}

// handleUndoProposal puts back what the files of an applied proposal held.
func (s *Server) handleUndoProposal(w http.ResponseWriter, r *http.Request) {
	s.changeProposal(w, r, func(id string, env proposal.Env) error {
		_, err := s.proposals.Undo(id, env)
		return err
	})
}

// handleDiscardProposal deletes a proposal that waits, or gives up an unfinished
// one. There may be no proposal to return then.
func (s *Server) handleDiscardProposal(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := s.proposals.Discard(id); err != nil {
		writeProposalError(w, err)
		return
	}
	s.forgetPassOf(id)
	w.WriteHeader(http.StatusNoContent)
}

// changeProposal runs change on the proposal of the request, and returns the
// proposal as it is then.
func (s *Server) changeProposal(w http.ResponseWriter, r *http.Request, change func(id string, env proposal.Env) error) {
	s.withProposalEnv(w, r, func(env proposal.Env) {
		id := chi.URLParam(r, "id")
		if err := change(id, env); err != nil {
			writeProposalError(w, err)
			return
		}
		detail, err := s.proposals.Detail(id, env)
		if err != nil {
			writeProposalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})
}

// writeProposalError answers a request about a proposal that failed.
func writeProposalError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, proposal.ErrDamaged):
		// Whatever is wrong with it, the request is not to blame.
	case errors.Is(err, proposal.ErrNotFound), errors.Is(err, proposal.ErrNoFinding):
		status = http.StatusNotFound
	case errors.Is(err, repolock.ErrClosed):
		status = http.StatusServiceUnavailable
	case errors.Is(err, proposal.ErrStale), errors.Is(err, proposal.ErrStatus),
		errors.Is(err, repolock.ErrBusy), errors.Is(err, errAgentAtWork),
		errors.Is(err, errAgentSession):
		status = http.StatusConflict
	case errors.Is(err, proposal.ErrRefused):
		status = http.StatusForbidden
	case errors.Is(err, proposal.ErrInvalid):
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, errorBody(err.Error()))
}
