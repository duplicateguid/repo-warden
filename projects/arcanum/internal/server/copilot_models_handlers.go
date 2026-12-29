package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"udit.ca/arcanum/internal/copilotmodels"
)

// copilotModelListTimeout bounds a model discovery request triggered by an
// API call or a fix run so neither blocks indefinitely on a wedged CLI.
const copilotModelListTimeout = 25 * time.Second

// availableCopilotModels returns the model catalogue of the installed Copilot
// CLI, plus the provenance of that list.
func (s *Server) availableCopilotModels() ([]copilotmodels.Model, copilotmodels.Source) {
	if s.copilotModels == nil {
		s.copilotModels = copilotmodels.NewLister()
	}
	ctx, cancel := context.WithTimeout(s.workContext(), copilotModelListTimeout)
	defer cancel()
	return s.copilotModels.List(ctx)
}

// effectiveCopilotModel reports the model the CVE fix workflow would actually
// invoke for a configured value, and whether that is an auto-correction worth
// persisting.
//
// The non-authoritative branch is the reason this is shared rather than a
// plain Resolve call at each site: when discovery fails, a shell-safe
// configured value is used verbatim instead of being "corrected" against a
// catalogue we do not trust. The API must report the same answer the invocation
// path takes, or Settings would name a model the fixer is not going to run.
func effectiveCopilotModel(
	configured string,
	available []copilotmodels.Model,
	src copilotmodels.Source,
) (model string, corrected bool) {
	resolved, changed := copilotmodels.Resolve(configured, available)
	if !changed {
		return resolved, false
	}
	if !src.Authoritative() {
		if copilotmodels.IsValid(configured) {
			return configured, false
		}
		return copilotmodels.Default, false
	}
	return resolved, true
}

// resolveCopilotModel returns the model the CVE fix workflow should use.
//
// It reconciles the configured model against the live catalogue: a model that
// has been retired is auto-corrected to the newest model in the same family
// (or the default), and the correction is persisted so the UI and config.yaml
// stay truthful instead of silently drifting. A catalogue that is not
// authoritative (the fallback, or a stale cache left behind by a failed
// refresh) never rewrites configuration.
func (s *Server) resolveCopilotModel() string {
	var configured string
	s.readConfig(func() { configured = s.cfg.CopilotModel() })
	available, src := s.availableCopilotModels()

	resolved, corrected := effectiveCopilotModel(configured, available, src)
	if !corrected {
		return resolved
	}

	_, _ = fmt.Fprintf(s.logWriter, "copilot: fix model %q is unavailable, using %q\n", configured, resolved)
	s.persistCorrectedCopilotModel(configured, resolved)
	return resolved
}

// persistCorrectedCopilotModel stores an auto-corrected model under the config
// lock, but only while the configured value is still the one that was
// corrected: a concurrent PUT /config may have chosen a new model during
// discovery, and that explicit choice wins.
func (s *Server) persistCorrectedCopilotModel(configured, resolved string) {
	superseded := false
	err := s.updateConfig(func() {
		if s.cfg.CopilotModel() != configured {
			superseded = true
			return
		}
		s.cfg.Copilot.Model = resolved
	})
	if superseded {
		return
	}
	if err != nil {
		_, _ = fmt.Fprintf(s.logWriter, "copilot: failed to persist corrected fix model: %v\n", err)
	}
}

// copilotModelsResponse is the JSON payload for GET /api/copilot/models: the
// Copilot models available to the "Fix CVEs" workflow.
type copilotModelsResponse struct {
	// Models holds only models this account may actually use, not every
	// identifier the CLI recognises.
	Models     []copilotmodels.Model `json:"models"`
	Configured string                `json:"configured"`
	// Resolved is the model that will actually be used. A retired configured
	// model is upgraded, and Corrected is then true.
	Resolved  string `json:"resolved"`
	Corrected bool   `json:"corrected"`
	// Source is "cli" for a live, authoritative list from the installed Copilot
	// CLI, "stale" for real models from an expired cache because discovery is
	// failing (nothing is corrected then), and "fallback" for the built-in list
	// used when discovery is unavailable.
	Source string `json:"source"`
}

// handleListCopilotModels reports the models the installed Copilot CLI can
// actually use, along with the currently configured and effective fix models
// so the settings UI can render a picker and flag an auto-correction.
//
// "resolved" is computed with the same helper the fix workflow uses, so it is
// always the model that would actually be invoked — including when discovery
// failed and the configured value is therefore used verbatim.
func (s *Server) handleListCopilotModels(w http.ResponseWriter, r *http.Request) {
	available, src := s.availableCopilotModels()
	var configured string
	s.readConfig(func() { configured = s.cfg.CopilotModel() })
	resolved, corrected := effectiveCopilotModel(configured, available, src)

	if available == nil {
		available = []copilotmodels.Model{}
	}
	writeJSON(w, http.StatusOK, copilotModelsResponse{
		Models:     available,
		Configured: configured,
		Resolved:   resolved,
		Corrected:  corrected,
		Source:     src.String(),
	})
}
