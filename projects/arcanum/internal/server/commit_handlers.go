package server

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/git"
)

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

	ctx := s.changeContext()
	amend := func(ctx context.Context) error { return s.git.AmendAndPush(ctx, repoPath, body.Message, body.Push) }
	if err := s.whileHeld(r, repoPath, amend); err != nil {
		writeChangeError(w, err)
		return
	}

	info, err := s.git.GetRepoInfo(ctx, repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("commit amended, but "+errReadRepoState+err.Error()))
		return
	}
	msg, _ := s.git.GetLastCommitMessage(ctx, repoPath)

	type amendResponse struct {
		*git.RepoInfo
		LastCommitMessage string `json:"lastCommitMessage"`
		Pushed            bool   `json:"pushed"`
	}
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
