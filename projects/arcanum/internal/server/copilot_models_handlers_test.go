package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/copilotmodels"
)

// fakeCopilotACP is a canned `copilot --acp` session/new response. Only the
// models this account may use appear here, which is the point of the ACP
// probe: the CLI's documented catalogue is far wider.
const fakeCopilotACP = `{"jsonrpc":"2.0","id":2,"result":{"models":{"availableModels":[` +
	`{"modelId":"auto","name":"Auto"},` +
	`{"modelId":"claude-sonnet-5","name":"Claude Sonnet 5"},` +
	`{"modelId":"claude-opus-5","name":"Claude Opus 5"},` +
	`{"modelId":"gpt-5.6-sol","name":"GPT-5.6 Sol"}` +
	`]}}}`

// stubCopilotModels replaces the server's model lister with one that returns
// a canned ACP response, so tests never shell out to the real Copilot CLI.
func stubCopilotModels(srv *Server, out string, err error) {
	srv.copilotModels = copilotmodels.NewListerFunc(func(context.Context) (string, error) {
		return out, err
	})
}

func TestHandleListCopilotModels(t *testing.T) {
	tests := []struct {
		name          string
		configured    string
		acpOut        string
		acpErr        error
		wantSource    string
		wantResolved  string
		wantCorrected bool
	}{
		{
			name:         "lists models from the CLI",
			configured:   "claude-opus-5",
			acpOut:       fakeCopilotACP,
			wantSource:   "cli",
			wantResolved: "claude-opus-5",
		},
		{
			name:          "flags a retired model as corrected",
			configured:    "claude-opus-4.6",
			acpOut:        fakeCopilotACP,
			wantSource:    "cli",
			wantResolved:  "claude-opus-5",
			wantCorrected: true,
		},
		{
			name:         "falls back when discovery fails",
			configured:   "auto",
			acpErr:       errors.New("copilot: command not found"),
			wantSource:   "fallback",
			wantResolved: "auto",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{Copilot: config.CopilotConfig{Model: tt.configured}}
			srv := testServerWithRepos(t, cfg)
			stubCopilotModels(srv, tt.acpOut, tt.acpErr)

			rr := serveRecorder(srv, http.MethodGet, "/api/copilot/models", "")
			requireStatus(t, rr, http.StatusOK)

			var body struct {
				Models     []copilotmodels.Model `json:"models"`
				Configured string                `json:"configured"`
				Resolved   string                `json:"resolved"`
				Corrected  bool                  `json:"corrected"`
				Source     string                `json:"source"`
			}
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatalf("decoding response: %v", err)
			}
			if len(body.Models) == 0 {
				t.Fatalf("expected a non-empty model list")
			}
			for _, m := range body.Models {
				if m.ID == "" || m.Name == "" {
					t.Errorf("model missing id or display name: %+v", m)
				}
			}
			if tt.wantSource == "cli" && len(body.Models) != 4 {
				t.Errorf("expected only the 4 available models, got %v", body.Models)
			}
			if body.Configured != tt.configured {
				t.Errorf("configured = %q, want %q", body.Configured, tt.configured)
			}
			if body.Resolved != tt.wantResolved {
				t.Errorf("resolved = %q, want %q", body.Resolved, tt.wantResolved)
			}
			if body.Corrected != tt.wantCorrected {
				t.Errorf("corrected = %v, want %v", body.Corrected, tt.wantCorrected)
			}
			if body.Source != tt.wantSource {
				t.Errorf("source = %q, want %q", body.Source, tt.wantSource)
			}
		})
	}
}

func TestResolveCopilotModel(t *testing.T) {
	t.Run("persists an auto-corrected model", func(t *testing.T) {
		cfg := &config.Config{Copilot: config.CopilotConfig{Model: "claude-opus-4.6"}}
		srv := testServerWithRepos(t, cfg)
		stubCopilotModels(srv, fakeCopilotACP, nil)
		saved := 0
		srv.save = func(*config.Config) error {
			saved++
			return nil
		}

		if got := srv.resolveCopilotModel(); got != "claude-opus-5" {
			t.Fatalf("resolveCopilotModel() = %q, want claude-opus-5", got)
		}
		if srv.cfg.Copilot.Model != "claude-opus-5" {
			t.Errorf("config not updated, got %q", srv.cfg.Copilot.Model)
		}
		if saved != 1 {
			t.Errorf("save called %d times, want 1", saved)
		}
	})

	t.Run("leaves a valid model untouched", func(t *testing.T) {
		cfg := &config.Config{Copilot: config.CopilotConfig{Model: "gpt-5.6-sol"}}
		srv := testServerWithRepos(t, cfg)
		stubCopilotModels(srv, fakeCopilotACP, nil)
		srv.save = func(*config.Config) error {
			t.Error("save should not be called when nothing changed")
			return nil
		}

		if got := srv.resolveCopilotModel(); got != "gpt-5.6-sol" {
			t.Errorf("resolveCopilotModel() = %q, want gpt-5.6-sol", got)
		}
	})

	t.Run("keeps the configured model when discovery fails", func(t *testing.T) {
		cfg := &config.Config{Copilot: config.CopilotConfig{Model: "some-future-model-9"}}
		srv := testServerWithRepos(t, cfg)
		stubCopilotModels(srv, "", errors.New("no copilot"))
		srv.save = func(*config.Config) error {
			t.Error("save should not be called when discovery failed")
			return nil
		}

		if got := srv.resolveCopilotModel(); got != "some-future-model-9" {
			t.Errorf("resolveCopilotModel() = %q, want the configured model", got)
		}
	})

	t.Run("rejects an unsafe configured model when discovery fails", func(t *testing.T) {
		cfg := &config.Config{Copilot: config.CopilotConfig{Model: "evil; rm -rf /"}}
		srv := testServerWithRepos(t, cfg)
		stubCopilotModels(srv, "", errors.New("no copilot"))

		if got := srv.resolveCopilotModel(); got != copilotmodels.Default {
			t.Errorf("resolveCopilotModel() = %q, want the default", got)
		}
	})

	t.Run("tolerates a save failure", func(t *testing.T) {
		cfg := &config.Config{Copilot: config.CopilotConfig{Model: "claude-opus-4.6"}}
		srv := testServerWithRepos(t, cfg)
		stubCopilotModels(srv, fakeCopilotACP, nil)
		srv.save = func(*config.Config) error { return errors.New("disk full") }

		if got := srv.resolveCopilotModel(); got != "claude-opus-5" {
			t.Errorf("resolveCopilotModel() = %q, want claude-opus-5", got)
		}
	})

	t.Run("lazily creates a lister when unset", func(t *testing.T) {
		srv := testServerWithRepos(t, &config.Config{})
		srv.copilotModels = nil
		if _, ok := srv.availableCopilotModels(); srv.copilotModels == nil {
			t.Errorf("expected a lister to be created (fromCLI=%v)", ok)
		}
	})
}

func TestUpdateConfigCopilotSection(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "stores a valid model", body: `{"copilot":{"model":"claude-opus-5"}}`, want: "claude-opus-5"},
		{name: "trims whitespace", body: `{"copilot":{"model":"  gpt-5.6-sol  "}}`, want: "gpt-5.6-sol"},
		{name: "rejects an unsafe model", body: `{"copilot":{"model":"evil; rm -rf /"}}`, want: config.DefaultCopilotModel},
		{name: "empty resets to default", body: `{"copilot":{"model":""}}`, want: config.DefaultCopilotModel},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := testServerWithRepos(t, &config.Config{Copilot: config.CopilotConfig{Model: "claude-sonnet-5"}})
			rr := serveRecorder(srv, http.MethodPut, "/api/config", tt.body)
			requireStatus(t, rr, http.StatusOK)

			if srv.cfg.Copilot.Model != tt.want {
				t.Errorf("model = %q, want %q", srv.cfg.Copilot.Model, tt.want)
			}
		})
	}
}

func TestUpdateConfigPreservesCopilotSectionWhenAbsent(t *testing.T) {
	srv := testServerWithRepos(t, &config.Config{Copilot: config.CopilotConfig{Model: "claude-opus-5"}})

	rr := serveRecorder(srv, http.MethodPut, "/api/config", `{"theme":"dark"}`)
	requireStatus(t, rr, http.StatusOK)

	if srv.cfg.Copilot.Model != "claude-opus-5" {
		t.Errorf("model = %q, want it preserved", srv.cfg.Copilot.Model)
	}
}

// TestResolveCopilotModelDoesNotRewriteConfigFromStaleCache pins the invariant
// that a failed discovery never persists a correction: a model added after the
// cached catalogue was fetched must not look retired.
func TestResolveCopilotModelDoesNotRewriteConfigFromStaleCache(t *testing.T) {
	now := time.Now()
	fail := false
	lister := copilotmodels.NewListerFunc(func(context.Context) (string, error) {
		if fail {
			return "", errors.New("copilot: command not found")
		}
		return fakeCopilotACP, nil
	})
	lister.SetClock(func() time.Time { return now })

	cfg := &config.Config{Copilot: config.CopilotConfig{Model: "claude-opus-5"}}
	srv := testServerWithRepos(t, cfg)
	srv.copilotModels = lister
	srv.save = func(*config.Config) error {
		t.Error("save must not be called while discovery is failing")
		return nil
	}

	// Warm the cache, then configure a model that is newly available but absent
	// from that cache, and let the refresh fail.
	if got := srv.resolveCopilotModel(); got != "claude-opus-5" {
		t.Fatalf("warm-up resolveCopilotModel() = %q, want claude-opus-5", got)
	}
	srv.cfg.Copilot.Model = "claude-opus-6"
	now = now.Add(2 * copilotmodels.DefaultTTL)
	fail = true

	if got := srv.resolveCopilotModel(); got != "claude-opus-6" {
		t.Errorf("resolveCopilotModel() = %q, want the configured claude-opus-6", got)
	}
	if srv.cfg.Copilot.Model != "claude-opus-6" {
		t.Errorf("config model = %q, want it left alone", srv.cfg.Copilot.Model)
	}
}

// TestListCopilotModelsReportsStaleSource checks the API distinguishes a stale
// cache from a live CLI answer and never flags a correction against it.
func TestListCopilotModelsReportsStaleSource(t *testing.T) {
	now := time.Now()
	fail := false
	lister := copilotmodels.NewListerFunc(func(context.Context) (string, error) {
		if fail {
			return "", errors.New("copilot: command not found")
		}
		return fakeCopilotACP, nil
	})
	lister.SetClock(func() time.Time { return now })

	cfg := &config.Config{Copilot: config.CopilotConfig{Model: "claude-opus-6"}}
	srv := testServerWithRepos(t, cfg)
	srv.copilotModels = lister
	_, _ = srv.availableCopilotModels()
	now = now.Add(2 * copilotmodels.DefaultTTL)
	fail = true

	rr := serveRecorder(srv, http.MethodGet, "/api/copilot/models", "")
	requireStatus(t, rr, http.StatusOK)

	var body struct {
		Corrected bool   `json:"corrected"`
		Source    string `json:"source"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if body.Source != "stale" {
		t.Errorf("source = %q, want %q", body.Source, "stale")
	}
	if body.Corrected {
		t.Error("corrected must be false for a non-authoritative catalogue")
	}
}

// TestListCopilotModelsReportsInvocationModelWhenDiscoveryFails is the
// regression guard for the API and the fixer disagreeing: when discovery has
// failed, the fix run invokes the configured model verbatim (as long as it is
// shell-safe), so the endpoint must report that model rather than the one
// Resolve would have picked against an untrusted catalogue.
func TestListCopilotModelsReportsInvocationModelWhenDiscoveryFails(t *testing.T) {
	lister := copilotmodels.NewListerFunc(func(context.Context) (string, error) {
		return "", errors.New("copilot: command not found")
	})

	const configured = "some-future-model-9"
	cfg := &config.Config{Copilot: config.CopilotConfig{Model: configured}}
	srv := testServerWithRepos(t, cfg)
	srv.copilotModels = lister

	rr := serveRecorder(srv, http.MethodGet, "/api/copilot/models", "")
	requireStatus(t, rr, http.StatusOK)

	var body struct {
		Configured string `json:"configured"`
		Resolved   string `json:"resolved"`
		Corrected  bool   `json:"corrected"`
		Source     string `json:"source"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if body.Source != "fallback" {
		t.Errorf("source = %q, want %q", body.Source, "fallback")
	}
	if body.Resolved != configured {
		t.Errorf("resolved = %q, want %q (must match what the fixer invokes)", body.Resolved, configured)
	}
	if body.Corrected {
		t.Error("corrected must be false when the catalogue is not authoritative")
	}
	if got := srv.resolveCopilotModel(); got != body.Resolved {
		t.Errorf("resolveCopilotModel() = %q but the API reported %q", got, body.Resolved)
	}
}

// TestResolveCopilotModelConcurrentWithConfigUpdate exercises the auto-fix
// running in a background goroutine while PUT /config mutates and saves the
// same config, which raced before the config lock was introduced.
func TestResolveCopilotModelConcurrentWithConfigUpdate(t *testing.T) {
	cfg := &config.Config{Copilot: config.CopilotConfig{Model: "claude-opus-4.6"}}
	srv := testServerWithRepos(t, cfg)
	stubCopilotModels(srv, fakeCopilotACP, nil)
	srv.save = func(c *config.Config) error {
		_, err := json.Marshal(c)
		return err
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = srv.resolveCopilotModel()
		}()
		go func() {
			defer wg.Done()
			rr := serveRecorder(srv, http.MethodPut, "/api/config", `{"copilot":{"model":"gpt-5.6-sol"}}`)
			if rr.Code != http.StatusOK {
				t.Errorf("PUT /api/config = %d, want 200", rr.Code)
			}
		}()
	}
	wg.Wait()

	switch srv.cfg.Copilot.Model {
	case "gpt-5.6-sol", "claude-opus-5":
	default:
		t.Errorf("final model = %q, want one of the two writers' values", srv.cfg.Copilot.Model)
	}
}
