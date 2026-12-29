package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/golemstats"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	golemStatsDefaultDays = 30
	golemStatsDaysParam   = "days"
)

// golemStatsResponse is the JSON payload for GET /api/repos/{id}/golem-stats.
type golemStatsResponse struct {
	// Available is false when golem has saved nothing for the repository.
	Available bool               `json:"available"`
	Summary   golemstats.Summary `json:"summary"`
	// Golem is absent when `gol stats --json` did not answer and arc worked the
	// summary out itself.
	Golem *golemstats.Golem `json:"golem,omitempty" ts:"GolemStatsDetail"`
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

// golemStatsFromGol asks golem for the stats of the repository at repoPath.
func golemStatsFromGol(ctx context.Context, repoPath string, days int) (golemstats.Report, error) {
	// gol runs inside the repository, so only absolute PATH entries are
	// searched or handed on: a relative one would name a place in it.
	path := absolutePathList(shellenv.ExpandedPath())
	golPath, err := lookPathFn(cmdGol, path)
	if err != nil {
		return golemstats.Report{}, err
	}
	gol := golemstats.Gol{Path: golPath, Env: shellenv.CommandEnv(path)}
	return gol.Stats(ctx, repoPath, days)
}

// absolutePathList drops the relative entries of a PATH.
func absolutePathList(path string) string {
	dirs := slices.DeleteFunc(filepath.SplitList(path), func(dir string) bool { return !filepath.IsAbs(dir) })
	return strings.Join(dirs, string(os.PathListSeparator))
}

// loadGolemRuns reads the runs saved for the repository at repoPath.
func loadGolemRuns(ctx context.Context, repoPath string) ([]golemstats.Run, error) {
	// A repository without a remote has no name arc could file it under.
	remoteURL, _ := git.GetRemoteURL(ctx, repoPath)
	return golemstats.Load(golemstats.Dir(), golemstats.RepoKey(remoteURL))
}

// handleGolemStats gives the golem stats saved on this machine for one
// repository. They come from golem itself; when gol or its stats plugin is
// missing or too old, arc summarises the saved runs.
func (s *Server) handleGolemStats(w http.ResponseWriter, r *http.Request) {
	repoPath := s.findRepoByID(chi.URLParam(r, "id"))
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	days := golemStatsDays(r)

	if report, err := golemStatsFromGol(r.Context(), repoPath, days); err == nil {
		available := report.HasData()
		if !available {
			// Nothing in this window; older runs still count.
			runs, _ := loadGolemRuns(r.Context(), repoPath)
			available = len(runs) > 0
		}
		writeJSON(w, http.StatusOK, golemStatsResponse{Available: available, Summary: report.Summary, Golem: &report.Golem})
		return
	}

	runs, err := loadGolemRuns(r.Context(), repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, golemStatsResponse{
		Available: len(runs) > 0,
		Summary:   golemstats.Summarise(runs, days, time.Now()),
	})
}
