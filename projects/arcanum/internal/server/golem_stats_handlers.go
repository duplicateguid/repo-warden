package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/golemstats"
)

const (
	golemStatsDefaultDays = 30
	golemStatsDaysParam   = "days"
)

// golemStatsResponse is the JSON payload for GET /api/repos/{id}/golem-stats.
// Available is false when golem has saved no runs for the repository.
type golemStatsResponse struct {
	Available bool               `json:"available"`
	Summary   golemstats.Summary `json:"summary"`
}

// golemStatsDays reads the ?days= window: 0 covers every saved run, and a
// missing or invalid value falls back to the default.
func golemStatsDays(r *http.Request) int {
	days, err := strconv.Atoi(r.URL.Query().Get(golemStatsDaysParam))
	if err != nil || days < 0 {
		return golemStatsDefaultDays
	}
	return days
}

// handleGolemStats summarises the golem runs saved on this machine for one
// repository: how many, how often they pass, how long they take, and what is
// slowest or fails most.
func (s *Server) handleGolemStats(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	// A repository without a remote has no name golem could file it under.
	remoteURL, _ := git.GetRemoteURL(repoPath)
	runs, err := golemstats.Load(golemstats.Dir(), golemstats.RepoKey(remoteURL))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, golemStatsResponse{
		Available: len(runs) > 0,
		Summary:   golemstats.Summarise(runs, golemStatsDays(r), time.Now()),
	})
}
