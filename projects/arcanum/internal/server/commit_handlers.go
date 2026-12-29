package server

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/git"
)

// amendResponse is the JSON payload for POST /api/repos/{id}/amend.
type amendResponse struct {
	*git.RepoInfo
	LastCommitMessage string `json:"lastCommitMessage"`
	Pushed            bool   `json:"pushed"`
}

func (s *Server) handleRepoAmend(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	var body struct {
		Push    bool   `json:"push"`
		Message string `json:"message"`
	}
	body.Push = true // default to push
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err.Error() != "EOF" {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return
	}

	var info *git.RepoInfo
	var infoErr error
	var msg string
	err := s.whileHeld(r, repoPath, func(ctx context.Context) error {
		if err := s.git.AmendAndPush(ctx, repoPath, body.Message, body.Push); err != nil {
			return err
		}
		reading, cancel := afterChange(ctx)
		defer cancel()
		info, infoErr = s.git.GetRepoInfo(reading, repoPath)
		msg, _ = s.git.GetLastCommitMessage(reading, repoPath)
		return nil
	})
	if err != nil {
		writeChangeError(w, err)
		return
	}
	if infoErr != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("commit amended, but "+errReadRepoState+infoErr.Error()))
		return
	}

	s.attachStoredState(info)
	writeJSON(w, http.StatusOK, amendResponse{
		RepoInfo:          info,
		LastCommitMessage: msg,
		Pushed:            body.Push,
	})
}

func (s *Server) handleRepoLastCommit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	msg, err := s.git.GetLastCommitMessage(r.Context(), repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": msg})
}
