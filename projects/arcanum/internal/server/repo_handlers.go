package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/parallel"
	"udit.ca/arcanum/internal/refresh"
)

func (s *Server) handleListRepos(w http.ResponseWriter, r *http.Request) {
	s.reloadConfigIfChanged()
	repoPaths, ecoIndex := s.repoSnapshot()

	// Gather per-repo git info concurrently: each GetRepoInfo shells out to
	// several git subprocesses, so a serial loop makes latency the sum of every
	// repo. The fan-out is order-preserving, so results stay in config order.
	repos := parallel.Map(repoPaths, func(_ int, repoPath string) *git.RepoInfo {
		return s.repoInfoForList(r.Context(), repoPath)
	})

	// Post-process serially: attaching security summaries touches shared stores,
	// and this work is cheap relative to the git fan-out above.
	for i, repoPath := range repoPaths {
		info := repos[i]
		eco := ecoIndex[repoPath]
		info.Ecosystems = eco.Ecosystems
		info.EcosystemPaths = eco.Paths
		s.attachStoredState(info)
	}
	writeJSON(w, http.StatusOK, s.summariseRepos(repoPaths, repos))
}

// repoInfoForList returns the git.RepoInfo for a repo path, synthesizing a
// placeholder record that says so when the repo is missing or cannot be read. It only
// touches per-repo state, so it is safe to call concurrently across repos.
func (s *Server) repoInfoForList(ctx context.Context, repoPath string) *git.RepoInfo {
	info, err := s.readRepoInfo(ctx, repoPath)
	if err != nil {
		status, reason := git.StatusUnreadable, err.Error()
		if _, statErr := os.Stat(repoPath); os.IsNotExist(statErr) {
			status, reason = git.StatusMissing, ""
		}
		info = &git.RepoInfo{
			ID:     git.PathToID(repoPath),
			Name:   filepath.Base(repoPath),
			Path:   repoPath,
			Branch: "unknown",
			Status: status,
			Error:  reason,

			RemoteProtocol: git.ProtocolUnknown,
		}
	}
	return info
}

// writeRepoInfo responds with the current state of a repo, or with an error when
// it cannot be read.
func (s *Server) writeRepoInfo(ctx context.Context, w http.ResponseWriter, repoPath string) {
	info, err := s.readRepoInfo(ctx, repoPath)
	s.writeReadRepoInfo(w, repoPath, info, err)
}

// writeReadRepoInfo is writeRepoInfo for what readRepoInfo returned.
func (s *Server) writeReadRepoInfo(w http.ResponseWriter, repoPath string, info *git.RepoInfo, err error) {
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	info.Ecosystems, info.EcosystemPaths = s.repoEcosystems(repoPath)

	s.attachStoredState(info)
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleRepoStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	s.writeRepoInfo(r.Context(), w, repoPath)
}

func (s *Server) handleRepoFetch(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	ctx := s.changeContext()
	if err := s.git.Fetch(ctx, repoPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	s.writeRepoInfo(ctx, w, repoPath)
}

func (s *Server) handleRepoPull(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	var info *git.RepoInfo
	var infoErr error
	err := s.whileHeld(r, repoPath, func(ctx context.Context) error {
		if err := s.git.Pull(ctx, repoPath); err != nil {
			return err
		}
		reading, cancel := afterChange(ctx)
		defer cancel()
		info, infoErr = s.readRepoInfo(reading, repoPath)
		return nil
	})
	if err != nil {
		writeChangeError(w, err)
		return
	}

	s.writeReadRepoInfo(w, repoPath, info, infoErr)
}

func (s *Server) handleSwitchToSSH(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	ctx := s.changeContext()
	if _, err := git.SwitchOriginToSSH(ctx, repoPath); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(err.Error()))
		return
	}

	s.writeRepoInfo(ctx, w, repoPath)
}

func (s *Server) handleRepoRefreshBranches(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	var result *refresh.RepoResult
	err := s.whileHeld(r, repoPath, func(ctx context.Context) error {
		result = refresh.RefreshRepo(ctx, repoPath, git.DefaultRunner())
		return nil
	})
	if err != nil {
		writeChangeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) findRepoByID(id string) string {
	for _, repoPath := range s.RepoPaths() {
		if git.PathToID(repoPath) == id {
			return repoPath
		}
	}
	return ""
}

func (s *Server) handleDeleteRepo(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	if err := os.RemoveAll(repoPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("failed to delete directory: "+err.Error()))
		return
	}

	if s.updateConfig(func() { s.cfg.RemoveRepo(repoPath) }) != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errSaveFailed))
		return
	}
	s.syncStates.Forget(repoPath)

	writeJSON(w, http.StatusOK, map[string]string{"deleted": repoPath})
}
