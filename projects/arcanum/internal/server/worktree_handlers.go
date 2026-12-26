package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/git"
)

const (
	errWorktreeNotFound  = "worktree not found for this repository"
	errWorktreeMain      = "the main worktree cannot be removed"
	errWorktreePathEmpty = "worktree path is required"
)

// handleListWorktrees returns the worktrees linked to a repository.
func (s *Server) handleListWorktrees(w http.ResponseWriter, r *http.Request) {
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
	if worktrees == nil {
		worktrees = []git.WorktreeInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"worktrees": worktrees})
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
//
// The comparison is lexical: a trailing slash or a "." or ".." element does not
// matter. Relative paths and paths through a symlink match nothing, because git
// lists absolute, resolved paths, and are therefore refused.
func (s *Server) resolveWorktreeTarget(repoPath, requested string) (target string, status int, msg string) {
	worktrees, err := s.git.ListWorktrees(repoPath)
	if err != nil {
		return "", http.StatusInternalServerError, err.Error()
	}
	cleaned := filepath.Clean(requested)
	for _, wt := range worktrees {
		if filepath.Clean(wt.Path) != cleaned {
			continue
		}
		if wt.IsMain {
			return "", http.StatusBadRequest, errWorktreeMain
		}
		return wt.Path, 0, ""
	}
	return "", http.StatusNotFound, errWorktreeNotFound
}

// handlePruneWorktrees removes stale worktrees: merged clean worktrees and
// administrative entries whose working directories are gone.
func (s *Server) handlePruneWorktrees(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	if err := s.git.PruneStaleWorktrees(repoPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	s.writeRepoWithWorktrees(w, repoPath)
}

// writeRepoWithWorktrees responds with the refreshed worktree list for a repo.
func (s *Server) writeRepoWithWorktrees(w http.ResponseWriter, repoPath string) {
	worktrees, err := s.git.ListWorktrees(repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	if worktrees == nil {
		worktrees = []git.WorktreeInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"worktrees": worktrees})
}
