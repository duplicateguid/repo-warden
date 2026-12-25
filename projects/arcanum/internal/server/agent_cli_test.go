package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/copilotmodels"
	"udit.ca/arcanum/internal/security"
)

func TestResolveFixAgent(t *testing.T) {
	tests := []struct {
		name string
		cfg  *config.Config
		want security.FixAgent
	}{
		{
			name: "defaults to claude with the CLI default model",
			cfg:  &config.Config{},
			want: security.FixAgent{CLI: agentcli.Claude, Model: agentcli.ClaudeDefaultModel},
		},
		{
			name: "claude with a configured model",
			cfg:  &config.Config{AgentCLI: "claude", Claude: config.ClaudeConfig{Model: "opus"}},
			want: security.FixAgent{CLI: agentcli.Claude, Model: "opus"},
		},
		{
			name: "unsafe claude model degrades to the default",
			cfg:  &config.Config{Claude: config.ClaudeConfig{Model: "x; rm -rf /"}},
			want: security.FixAgent{CLI: agentcli.Claude, Model: agentcli.ClaudeDefaultModel},
		},
		{
			name: "copilot resolves against the copilot catalogue",
			cfg:  &config.Config{AgentCLI: "copilot", Copilot: config.CopilotConfig{Model: "gpt-5.6-sol"}},
			want: security.FixAgent{CLI: agentcli.Copilot, Model: "gpt-5.6-sol"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := testServerWithRepos(t, tt.cfg)
			stubCopilotModels(srv, fakeCopilotACP, nil)
			if got := srv.resolveFixAgent(); got != tt.want {
				t.Errorf("resolveFixAgent() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestResolveFixAgentClaudeSkipsCopilotDiscovery guards the reason the CLI is
// configurable at all: a Claude-only machine must never invoke Copilot.
func TestResolveFixAgentClaudeSkipsCopilotDiscovery(t *testing.T) {
	srv := testServerWithRepos(t, &config.Config{AgentCLI: "claude"})
	discovered := false
	srv.copilotModels = copilotmodels.NewListerFunc(func(context.Context) (string, error) {
		discovered = true
		return "", errors.New("copilot must not be consulted")
	})

	srv.resolveFixAgent()

	if discovered {
		t.Error("resolveFixAgent() consulted the Copilot CLI while Claude was selected")
	}
}

func TestUpdateConfigAgentSettings(t *testing.T) {
	tests := []struct {
		name      string
		body      map[string]any
		wantCLI   string
		wantModel string
	}{
		{name: "selects copilot", body: map[string]any{"agent_cli": "copilot"}, wantCLI: "copilot", wantModel: "sonnet"},
		{name: "unsupported CLI is normalised", body: map[string]any{"agent_cli": "cursor"}, wantCLI: "claude", wantModel: "sonnet"},
		{name: "stores a claude model", body: map[string]any{"claude": map[string]any{"model": "haiku"}}, wantCLI: "claude", wantModel: "haiku"},
		{name: "rejects an unsafe claude model", body: map[string]any{"claude": map[string]any{"model": "$(id)"}}, wantCLI: "claude", wantModel: agentcli.ClaudeDefaultModel},
		{name: "unrelated update leaves agent settings alone", body: map[string]any{"refresh_interval": 5}, wantCLI: "claude", wantModel: "sonnet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{AgentCLI: "claude", Claude: config.ClaudeConfig{Model: "sonnet"}}
			srv := testServerWithRepos(t, cfg)
			payload, err := json.Marshal(tt.body)
			if err != nil {
				t.Fatal(err)
			}
			req := newLocalRequest(http.MethodPut, "/api/config", bytes.NewReader(payload))
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
			}
			if srv.cfg.AgentCLI != tt.wantCLI || srv.cfg.Claude.Model != tt.wantModel {
				t.Errorf("agent_cli=%q claude.model=%q, want %q / %q", srv.cfg.AgentCLI, srv.cfg.Claude.Model, tt.wantCLI, tt.wantModel)
			}
		})
	}
}
