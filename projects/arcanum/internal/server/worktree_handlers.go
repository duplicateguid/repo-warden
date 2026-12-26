package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
)

const (
	errWorktreeNotFound  = "worktree not found for this repository"
	errWorktreeMain      = "the main worktree cannot be removed"
	errWorktreePathEmpty = "worktree path is required"
	errWorktreeDirGone   = "the worktree's directory does not exist"

	// Why a prune is refused outright. Each is followed by the detail.
	errPruneSessionsUnknown = "nothing was pruned, because the agent sessions could not be read, so no worktree can be taken to be free of one: "
	errPruneRegistrySkipped = "nothing was pruned, because %d session registry file(s) in %s could not be read, so a live agent session may be missing from the list; repair or delete the unreadable files there and prune again"
	unknownRegistryDir      = "the session registry directory"
)

// handleListWorktrees returns the worktrees linked to a repository.
func (s *Server) handleListWorktrees(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	s.writeRepoWithWorktrees(w, repoPath)
}

// handleRemoveWorktree removes a linked worktree. The target path must belong
// to the repository and must not be the main worktree.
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

	target, status, msg := s.resolveWorktreeTarget(repoPath, body.Path)
	if msg != "" {
		writeJSON(w, status, errorBody(msg))
		return
	}

	if err := s.git.RemoveWorktree(repoPath, target, body.Force); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	s.writeRepoWithWorktrees(w, repoPath)
}

// resolveWorktreeTarget looks the requested path up in the repository's own
// worktree list and returns the matching non-main worktree's path as git spells
// it, so the requested string itself never reaches a git command. It returns an
// HTTP status and message when the path is refused, or an empty message on
// success.
func (s *Server) resolveWorktreeTarget(repoPath, requested string) (target string, status int, msg string) {
	wt, status, msg := s.findWorktree(repoPath, requested)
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
func (s *Server) findWorktree(repoPath, requested string) (wt git.WorktreeInfo, status int, msg string) {
	worktrees, err := s.git.ListWorktrees(repoPath)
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

// terminalDir is the directory a terminal request opens: the repository when
// the body names no path, otherwise the worktree of that repository the path
// names, as git spells it. The requested string is only ever compared, so it
// reaches no command. It returns an HTTP status and message when the request
// is refused.
func (s *Server) terminalDir(repoPath string, r *http.Request) (dir string, status int, msg string) {
	var body familiar.TerminalRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		return "", http.StatusBadRequest, errInvalidJSON
	}
	if body.Path == "" {
		return repoPath, 0, ""
	}
	wt, status, msg := s.findWorktree(repoPath, body.Path)
	if msg != "" {
		return "", status, msg
	}
	if !filepath.IsAbs(wt.Path) || !isExistingDir(wt.Path) {
		return "", http.StatusConflict, errWorktreeDirGone
	}
	return wt.Path, 0, ""
}

// handlePruneWorktrees removes the landed and orphaned worktrees of a
// repository and reports what it removed and what it left, with the reason.
//
// Nothing is removed unless every live session is known: a failed read of the
// sessions, or a registry file that could not be read, refuses the whole prune.
// A worktree with a live session in it, a locked one and one with uncommitted
// changes are always left. Git removes without --force, so it refuses a
// worktree that became dirty or locked after it was listed.
func (s *Server) handlePruneWorktrees(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	worktrees, err := s.git.ListWorktrees(repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	// The sessions are read after the listing, which takes the longer.
	snap, err := s.liveSessions()
	if refusal := s.pruneRefusal(snap, err); refusal != "" {
		writeJSON(w, http.StatusConflict, errorBody(refusal))
		return
	}

	remove, skipped := familiar.PlanPrune(worktrees, snap.Sessions, time.Now(), s.worktreeStaleAfter())
	removed := []string{}
	for _, wt := range remove {
		if rmErr := s.git.RemoveWorktree(repoPath, wt.Path, false); rmErr != nil {
			skipped = append(skipped, familiar.PruneSkip{Path: wt.Path, Reason: rmErr.Error()})
			continue
		}
		removed = append(removed, wt.Path)
	}

	left, err := s.loadWorktrees(repoPath)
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

// pruneRefusal says why a prune may not go ahead given what was read of the
// sessions, or "" when it may.
func (s *Server) pruneRefusal(snap familiar.Snapshot, err error) string {
	if err != nil {
		return errPruneSessionsUnknown + err.Error()
	}
	if snap.Skipped > 0 {
		return fmt.Sprintf(errPruneRegistrySkipped, snap.Skipped, cmp.Or(s.familiars.registryDir, unknownRegistryDir))
	}
	return ""
}

// writeRepoWithWorktrees responds with the refreshed worktree list for a repo,
// each with its state and session.
func (s *Server) writeRepoWithWorktrees(w http.ResponseWriter, repoPath string) {
	worktrees, err := s.loadWorktrees(repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"worktrees": s.worktreeViews(repoPath, worktrees)})
}
