package server

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/copilotmodels"
)

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	s.reloadConfigIfChanged()
	s.readConfig(func() { writeJSON(w, http.StatusOK, s.cfg) })
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(err.Error()))
		return
	}

	var newCfg config.Config
	if err := json.Unmarshal(bodyBytes, &newCfg); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(err.Error()))
		return
	}

	var dropped []string
	var budgetChanged bool
	toolBefore := s.agentTool()
	saveErr := s.updateConfig(func() {
		before := s.cfg.RepoPaths()
		budget := s.cfg.Instructions.WeightBudgetTokens
		s.applyNonZeroConfigFields(&newCfg)
		dropped = missingFrom(s.cfg.RepoPaths(), before)

		// PRDisplay and RefreshInterval use zero-value types (bool/int), so we
		// check if the key was actually present in the JSON payload to avoid
		// clobbering existing values with defaults on unrelated config updates.
		var raw map[string]json.RawMessage
		if json.Unmarshal(bodyBytes, &raw) == nil {
			s.applyPresentConfigFields(raw, &newCfg)
		}
		budgetChanged = s.cfg.Instructions.WeightBudgetTokens != budget
	})
	if saveErr != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errSaveFailed))
		return
	}

	s.syncStates.Forget(dropped...)
	if budgetChanged || s.agentTool() != toolBefore {
		s.requestInstructions(s.RepoPaths())
	}
	s.readConfig(func() { writeJSON(w, http.StatusOK, s.cfg) })
}

// missingFrom returns those of wanted that have does not hold.
func missingFrom(have, wanted []string) []string {
	var missing []string
	for _, path := range wanted {
		if !slices.Contains(have, path) {
			missing = append(missing, path)
		}
	}
	return missing
}

// applyNonZeroConfigFields copies the non-empty/non-zero fields of newCfg over
// the live config, leaving existing values untouched where newCfg is empty.
func (s *Server) applyNonZeroConfigFields(newCfg *config.Config) {
	if newCfg.ServerPort > 0 {
		s.cfg.ServerPort = newCfg.ServerPort
	}
	if newCfg.ScanRoots != nil {
		s.cfg.ScanRoots = newCfg.ScanRoots
	}
	if newCfg.Repos != nil {
		s.cfg.Repos = newCfg.Repos
	}
	if newCfg.PinnedRepos != nil {
		s.cfg.PinnedRepos = newCfg.PinnedRepos
	}
	if newCfg.AutoSyncExcludedRepos != nil {
		s.cfg.AutoSyncExcludedRepos = newCfg.AutoSyncExcludedRepos
	}
	if newCfg.TerminalEmulator != "" {
		s.cfg.TerminalEmulator = newCfg.TerminalEmulator
	}
	if newCfg.Theme != "" {
		s.cfg.Theme = newCfg.Theme
	}
}

// applyPresentConfigFields applies the config fields whose keys are present in
// the raw JSON payload. This preserves existing values for zero-valued types
// (bool/int) that were not included in the update.
func (s *Server) applyPresentConfigFields(raw map[string]json.RawMessage, newCfg *config.Config) {
	apply := func(key string, fn func()) {
		if _, ok := raw[key]; ok {
			fn()
		}
	}
	apply("pr_display", func() { s.cfg.PRDisplay = newCfg.PRDisplay })
	apply("refresh_interval", func() { s.cfg.RefreshInterval = newCfg.RefreshInterval })
	// Zero disables session persistence, and so would a negative size.
	apply("max_session_size_mb", func() { s.cfg.MaxSessionSizeMB = max(newCfg.MaxSessionSizeMB, 0) })
	apply("cluster_poll_interval", func() { s.cfg.ClusterPollInterval = newCfg.ClusterPollInterval })
	apply("pr_cache_ttl_minutes", func() { s.cfg.PRCacheTTLMinutes = newCfg.PRCacheTTLMinutes })
	apply("pr_expanded_view", func() { s.cfg.PRExpandedView = newCfg.PRExpandedView })
	apply("pr_layout", func() { s.cfg.PRLayout = config.NormalizePRLayout(newCfg.PRLayout) })
	apply("worktree_auto_prune", func() { s.cfg.WorktreeAutoPrune = newCfg.WorktreeAutoPrune })
	apply("daily_scan", func() { s.cfg.DailyScan = newCfg.DailyScan })
	apply("assisted_rebase", func() { s.cfg.AssistedRebase = newCfg.AssistedRebase })
	apply("editor", func() { s.cfg.Editor = strings.TrimSpace(newCfg.Editor) })
	apply("instructions", func() { s.cfg.Instructions = newCfg.Instructions.Normalized() })
	apply("jobs", func() { s.cfg.Jobs = newCfg.Jobs })
	apply("auto_update", func() { s.cfg.AutoUpdate = newCfg.AutoUpdate })
	apply("appearance", func() { s.cfg.Appearance = s.cfg.Appearance.ReplacedBy(newCfg.Appearance) })
	apply("agent_cli", func() { s.applyAgentCLIConfig(newCfg) })
	apply("claude", func() { s.applyClaudeConfig(newCfg) })
	apply("copilot", func() { s.applyCopilotConfig(newCfg) })
}

// applyCopilotConfig stores the submitted Copilot settings, rejecting a model
// identifier that is not shell-safe so a bad value can never be persisted.
func (s *Server) applyCopilotConfig(newCfg *config.Config) {
	model := strings.TrimSpace(newCfg.Copilot.Model)
	if model == "" || !copilotmodels.IsValid(model) {
		model = config.DefaultCopilotModel
	}
	s.cfg.Copilot.Model = model
}
