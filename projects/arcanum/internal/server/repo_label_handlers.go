package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/repolabel"
)

// repoLabelRunner runs the AI CLI for label suggestions. Tests replace it.
var repoLabelRunner repolabel.Runner = repolabel.RunCLI

// repoLabelUpdate is the body of PUT /api/repos/{id}/label. A field that is
// absent leaves that part of the label alone; an empty string clears it.
type repoLabelUpdate struct {
	Custom    *string `json:"custom"`
	Suggested *string `json:"suggested"`
}

// handleListRepoLabels returns every stored card label, keyed by repo id.
func (s *Server) handleListRepoLabels(w http.ResponseWriter, _ *http.Request) {
	s.reloadConfigIfChanged()
	labels := map[string]config.RepoLabel{}
	s.readConfig(func() {
		for _, repoPath := range s.cfg.RepoPaths() {
			if label := s.cfg.RepoLabel(repoPath); !label.IsEmpty() {
				labels[git.PathToID(repoPath)] = label
			}
		}
	})
	writeJSON(w, http.StatusOK, labels)
}

// handleUpdateRepoLabel sets or clears a repo's custom label, its suggested
// label, or both.
func (s *Server) handleUpdateRepoLabel(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	var body repoLabelUpdate
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(err.Error()))
		return
	}
	s.saveRepoLabel(w, repoPath, func(label *config.RepoLabel) {
		if body.Custom != nil {
			label.Custom = repolabel.Clean(*body.Custom)
		}
		if body.Suggested != nil {
			label.Suggested = repolabel.Clean(*body.Suggested)
		}
	})
}

// handleSuggestRepoLabel asks the configured AI CLI for a label and stores it
// as the repo's suggestion. The custom label is left alone.
func (s *Server) handleSuggestRepoLabel(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	cli, model := s.resolveLabelAgent()
	suggested, err := repolabel.Suggest(r.Context(), repoLabelRunner, cli, model, repoPath)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorBody(err.Error()))
		return
	}
	s.saveRepoLabel(w, repoPath, func(label *config.RepoLabel) { label.Suggested = suggested })
}

// saveRepoLabel applies change to the repo's stored label, persists it and
// writes the result.
func (s *Server) saveRepoLabel(w http.ResponseWriter, repoPath string, change func(*config.RepoLabel)) {
	var label config.RepoLabel
	err := s.updateConfig(func() {
		label = s.cfg.RepoLabel(repoPath)
		change(&label)
		s.cfg.SetRepoLabel(repoPath, label)
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errSaveFailed))
		return
	}
	writeJSON(w, http.StatusOK, label)
}

// resolveLabelAgent returns the AI CLI and model used for label suggestions:
// the same ones the user chose for agent workflows.
func (s *Server) resolveLabelAgent() (agentcli.CLI, string) {
	agent := s.resolveFixAgent()
	return agent.CLI, agent.Model
}
