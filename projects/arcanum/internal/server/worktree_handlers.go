package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
)

const (
	errWorktreeNotFound  = "worktree not found for this repository"
	errWorktreeMain      = "the main worktree cannot be removed"
	errWorktreePathEmpty = "worktree path is required"
	errWorktreeDirGone   = "the worktree's directory does not exist"

	// Why a single worktree is not removed, with or without force. It is
	// followed by the reason.
	errRemoveRefused = "the worktree was not removed, because "
	removeEndSession = "; end the session first"

	// The wording of familiar's refusals.
	errPruneNothing         = familiar.PruneNothing
	pruneKeptBecause        = familiar.PruneKeptBecause
	errPruneSessionsUnknown = familiar.PruneSessionsUnknown
	unknownRegistryDir      = familiar.UnknownRegistryDir
)

// handleListWorktrees returns the worktrees linked to a repository.
func (s *Server) handleListWorktrees(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	s.writeRepoWithWorktrees(r.Context(), w, repoPath)
}

// handleRemoveWorktree removes a linked worktree. The target path must belong
// to the repository, must not be the main worktree, and must have no live
// agent session in it. The worktree is held, as for a sync of it, so that it is
// not removed while one is at work in it.
func (s *Server) handleRemoveWorktree(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	var body struct {
		Path  string `json:"path"`
		Force bool   `json:"force"`
	}
	decodeErr := json.NewDecoder(r.Body).Decode(&body)
	if decodeErr != nil && !errors.Is(decodeErr, io.EOF) {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return
	}
	if body.Path == "" {
		writeJSON(w, http.StatusBadRequest, errorBody(errWorktreePathEmpty))
		return
	}

	ctx := s.changeContext()
	target, status, msg := s.resolveWorktreeTarget(ctx, repoPath, body.Path)
	if msg != "" {
		writeJSON(w, status, errorBody(msg))
		return
	}

	var refusal string
	var left []git.WorktreeInfo
	var listErr error
	err := s.whileWorktreeHeld(r, repoPath, target, func(ctx context.Context) error {
		// The sessions are read with the worktree held: the wait for it can be long.
		if refusal = s.removeRefusal(target); refusal != "" {
			return nil
		}
		if err := s.git.RemoveWorktree(ctx, repoPath, target, body.Force); err != nil {
			return err
		}
		reading, cancel := afterChange(ctx)
		defer cancel()
		left, listErr = s.loadWorktrees(reading, repoPath)
		return nil
	})
	switch {
	case err != nil:
		writeChangeError(w, err)
	case refusal != "":
		writeJSON(w, http.StatusConflict, errorBody(errRemoveRefused+refusal))
	default:
		s.writeWorktrees(w, repoPath, left, listErr)
	}
}

// removeRefusal says why the worktree at path may not be removed given the
// live agent sessions and the rebases that are with an agent, or "" when it may.
// It is the rule a prune applies:
// a session in the worktree or below it keeps it, and so do sessions that
// could not all be read. Force does not change it, since force is about the
// worktree's files, not about an agent working in them.
func (s *Server) removeRefusal(path string) string {
	if s.agentAt(path) {
		return errAgentAtWork.Error()
	}
	snap, err := s.liveSessions()
	if refusal := s.pruneRefusal(snap, err); refusal != "" {
		return refusal
	}
	if familiar.HasSessionIn(path, snap.Sessions) {
		return familiar.PruneSkipSession + removeEndSession
	}
	return ""
}

// resolveWorktreeTarget looks the requested path up in the repository's own
// worktree list and returns the matching non-main worktree's path as git spells
// it, so the requested string itself never reaches a git command. It returns an
// HTTP status and message when the path is refused, or an empty message on
// success.
func (s *Server) resolveWorktreeTarget(ctx context.Context, repoPath, requested string) (target string, status int, msg string) {
	wt, status, msg := s.findWorktree(ctx, repoPath, requested)
	if msg != "" {
		return "", status, msg
	}
	if wt.IsMain {
		return "", http.StatusBadRequest, errWorktreeMain
	}
	return wt.Path, 0, ""
}

// findWorktree returns the worktree of the repository that the requested path
// names, out of the list git gives, or an HTTP status and message when there is
// none.
//
// The comparison is lexical: a trailing slash or a "." or ".." element does not
// matter. Relative paths and paths through a symlink match nothing, because git
// lists absolute, resolved paths, and are therefore refused.
func (s *Server) findWorktree(ctx context.Context, repoPath, requested string) (wt git.WorktreeInfo, status int, msg string) {
	worktrees, err := s.git.ListWorktrees(ctx, repoPath)
	if err != nil {
		return git.WorktreeInfo{}, http.StatusInternalServerError, err.Error()
	}
	cleaned := filepath.Clean(requested)
	for _, wt := range worktrees {
		if filepath.Clean(wt.Path) == cleaned {
			return wt, 0, ""
		}
	}
	return git.WorktreeInfo{}, http.StatusNotFound, errWorktreeNotFound
}

// worktreeDir is the directory that a request to open a terminal or the editor
// means: the repository when the body names no path, otherwise the worktree of
// that repository the path names, as git spells it. The requested string is
// only ever compared, so it reaches no command. It returns an HTTP status and
// message when the request is refused.
func (s *Server) worktreeDir(repoPath string, r *http.Request) (dir string, status int, msg string) {
	var body familiar.TerminalRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		return "", http.StatusBadRequest, errInvalidJSON
	}
	if body.Path == "" {
		return repoPath, 0, ""
	}
	wt, status, msg := s.findWorktree(r.Context(), repoPath, body.Path)
	if msg != "" {
		return "", status, msg
	}
	if !filepath.IsAbs(wt.Path) || !isExistingDir(wt.Path) {
		return "", http.StatusConflict, errWorktreeDirGone
	}
	return wt.Path, 0, ""
}

// handlePruneWorktrees removes the landed and orphaned worktrees of a
// repository, with includeParked also its parked ones with nothing to lose,
// and reports what it removed and what it left, with the reason.
// See familiar.Pruner for what keeps a worktree.
func (s *Server) handlePruneWorktrees(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	var options familiar.PruneOptions
	// The body is optional: an empty one asks for no options.
	if err := json.NewDecoder(r.Body).Decode(&options); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return
	}

	ctx := s.changeContext()
	pruner := s.pruner(ctx)
	pruner.IncludeParked = options.IncludeParked
	// A removal that waits its turn gives up when the client leaves.
	pruner.Hold = s.holdWorktree(r.Context())
	removed, skipped, err := pruner.Prune(ctx, repoPath)
	var refused *familiar.PruneRefusedError
	if errors.As(err, &refused) {
		writeJSON(w, http.StatusConflict, errorBody(refused.Error()))
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	// The server can have been stopped since the last removal.
	reading, cancel := afterChange(ctx)
	defer cancel()
	left, err := s.loadWorktrees(reading, repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, familiar.PruneResponse{
		Worktrees: s.worktreeViews(repoPath, left),
		Removed:   removed,
		Skipped:   skipped,
	})
}

// pruneRefusal is familiar.PruneRefusal for this server's session registry.
func (s *Server) pruneRefusal(snap familiar.Snapshot, err error) string {
	return familiar.PruneRefusal(snap, err, s.familiars.registryDir)
}

// writeRepoWithWorktrees responds with the refreshed worktree list for a repo,
// each with its state and session.
func (s *Server) writeRepoWithWorktrees(ctx context.Context, w http.ResponseWriter, repoPath string) {
	worktrees, err := s.loadWorktrees(ctx, repoPath)
	s.writeWorktrees(w, repoPath, worktrees, err)
}

// writeWorktrees responds with a worktree list that was loaded, or with the
// error of loading it.
func (s *Server) writeWorktrees(w http.ResponseWriter, repoPath string, worktrees []git.WorktreeInfo, err error) {
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"worktrees": s.worktreeViews(repoPath, worktrees)})
}
