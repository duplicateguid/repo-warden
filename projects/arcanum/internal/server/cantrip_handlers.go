package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"udit.ca/arcanum/internal/cantrip"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/shellenv"
)

// mergedCantrips returns all cantrips (core + user) with user taking precedence.
// The result is a new map, built under cfgMu because the add and remove handlers
// edit the configured one in place. Callers must not already hold cfgMu.
func (s *Server) mergedCantrips() (merged map[string]config.Cantrip) {
	s.readConfig(func() { merged = cantrip.MergeWithCore(s.cfg.Cantrips) })
	return merged
}

// runCantrips calls run as work of the server and waits for it. The cantrips
// that run starts under its context are stopped, with all that they started,
// when the server is, and Close waits for them. Once the server is closed
// nothing runs: it answers 503 and returns false.
func (s *Server) runCantrips(w http.ResponseWriter, run func(ctx context.Context)) bool {
	done := make(chan struct{})
	started := s.startBG(func(ctx context.Context) {
		defer close(done)
		run(cantrip.ForService(ctx))
	})
	if !started {
		writeJSON(w, http.StatusServiceUnavailable, errorBody(errStopping.Error()))
		return false
	}
	<-done
	return true
}

// handleListCantrips answers with every cantrip, keyed by name.
func (s *Server) handleListCantrips(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.mergedCantrips())
}

func (s *Server) handleCheckCantrip(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	merged := s.mergedCantrips()
	c, ok := merged[name]
	if !ok {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(errorBody(errCantripNotFound))
		return
	}

	var body struct {
		Repo string `json:"repo"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.Repo == "" {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(errorBody("repo path required"))
		return
	}

	var available bool
	if !s.runCantrips(w, func(ctx context.Context) {
		available = cantrip.MatchesRepo(c.Repos, body.Repo) && cantrip.CheckCondition(ctx, c.Condition, body.Repo, shellenv.CommandEnv(shellenv.ExpandedPath()))
	}) {
		return
	}

	w.Header().Set(headerContentType, mimeApplicationJSON)
	_ = json.NewEncoder(w).Encode(map[string]bool{jsonKeyAvailable: available})
}

func (s *Server) handleRunCantrip(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	merged := s.mergedCantrips()
	c, ok := merged[name]
	if !ok {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(errorBody(errCantripNotFound))
		return
	}

	var body struct {
		Repo string `json:"repo"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(errorBody(errInvalidJSON))
		return
	}

	var repos []string
	if body.Repo != "" {
		repos = []string{body.Repo}
	} else if c.Scope == "all" {
		repos = s.RepoPaths()
	} else {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(errorBody("repo path required for single-scope cantrip"))
		return
	}

	// Not the request's context: a cantrip goes on when the page is closed.
	var results []cantrip.Result
	if !s.runCantrips(w, func(ctx context.Context) {
		results = cantrip.Execute(ctx, name, c, repos, shellenv.CommandEnv(shellenv.ExpandedPath()))
	}) {
		return
	}
	s.recordCantripRuns(name, results)

	w.Header().Set(headerContentType, mimeApplicationJSON)
	_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
}

func (s *Server) handleCantripAvailability(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Repo string `json:"repo"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.Repo == "" {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(errorBody("repo path required"))
		return
	}

	merged := s.mergedCantrips()
	var avail map[string]bool
	if !s.runCantrips(w, func(ctx context.Context) {
		avail = cantrip.Available(ctx, merged, body.Repo, shellenv.CommandEnv(shellenv.ExpandedPath()))
	}) {
		return
	}

	w.Header().Set(headerContentType, mimeApplicationJSON)
	_ = json.NewEncoder(w).Encode(map[string]any{"availability": avail})
}

func (s *Server) handleAddCantrip(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Run         string `json:"run"`
		Scope       string `json:"scope"`
		Group       string `json:"group"`
		Output      string `json:"output"`
		Condition   string `json:"condition"`
		Reason      string `json:"reason"`
		Confirm     bool   `json:"confirm"`
		Repos       string `json:"repos"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(errorBody(errInvalidJSON))
		return
	}
	if body.Name == "" || body.Run == "" {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(errorBody("name and run are required"))
		return
	}
	if strings.ContainsAny(body.Name, " \t") {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(errorBody("cantrip name must not contain spaces"))
		return
	}

	scope := body.Scope
	if scope == "" {
		scope = "single"
	}

	added := config.Cantrip{
		Description: body.Description,
		Run:         body.Run,
		Scope:       scope,
		Group:       body.Group,
		Output:      body.Output,
		Condition:   body.Condition,
		Reason:      body.Reason,
		Confirm:     body.Confirm,
		Repos:       body.Repos,
	}
	if err := cantrip.ValidateCantrip(added); err != nil {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(errorBody(err.Error()))
		return
	}

	// The existence check and the insert share one critical section so two
	// concurrent creates cannot both see the name as free.
	if bad := s.mutateConfig(func() *configRejection {
		if s.cfg.Cantrips == nil {
			s.cfg.Cantrips = make(map[string]config.Cantrip)
		}
		if _, exists := s.cfg.Cantrips[body.Name]; exists {
			return &configRejection{status: http.StatusConflict, msg: "cantrip already exists"}
		}
		s.cfg.Cantrips[body.Name] = added
		return nil
	}); bad != nil {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(bad.status)
		_ = json.NewEncoder(w).Encode(errorBody(bad.msg))
		return
	}

	w.Header().Set(headerContentType, mimeApplicationJSON)
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{jsonKeyStatus: "created", "name": body.Name})
}

func (s *Server) handleRemoveCantrip(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	// Refuse to remove core cantrips.
	core := cantrip.CoreCantrips()
	if core[name].Core {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(errorBody("cannot remove core cantrip; create a user cantrip with the same name to override"))
		return
	}

	if bad := s.mutateConfig(func() *configRejection {
		if _, exists := s.cfg.Cantrips[name]; !exists {
			return &configRejection{status: http.StatusNotFound, msg: errCantripNotFound}
		}
		delete(s.cfg.Cantrips, name)
		return nil
	}); bad != nil {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(bad.status)
		_ = json.NewEncoder(w).Encode(errorBody(bad.msg))
		return
	}

	w.Header().Set(headerContentType, mimeApplicationJSON)
	_ = json.NewEncoder(w).Encode(map[string]string{jsonKeyStatus: "removed"})
}
