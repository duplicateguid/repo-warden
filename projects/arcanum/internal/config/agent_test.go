package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopilotModel(t *testing.T) {
	tests := []struct {
		name string
		cfg  *Config
		want string
	}{
		{name: "unset falls back to the default", cfg: &Config{}, want: DefaultCopilotModel},
		{name: "configured value wins", cfg: &Config{Copilot: CopilotConfig{Model: "claude-opus-5"}}, want: "claude-opus-5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.CopilotModel(); got != tt.want {
				t.Errorf("CopilotModel() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSaveTo_CopilotRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "copilot.yaml")
	original := &Config{Copilot: CopilotConfig{Model: "gpt-5.6-sol"}}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}
	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	if loaded.Copilot.Model != "gpt-5.6-sol" {
		t.Errorf("copilot.model = %q, want gpt-5.6-sol", loaded.Copilot.Model)
	}
}

func TestLoadFrom_CopilotDefaults(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{name: "missing section falls back to the default model", yaml: "server_port: 9000\n", want: DefaultCopilotModel},
		{name: "empty model falls back to the default model", yaml: "copilot:\n  model: \"\"\n", want: DefaultCopilotModel},
		{name: "explicit model is preserved", yaml: "copilot:\n  model: claude-opus-5\n", want: "claude-opus-5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cfg.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom: %v", err)
			}
			if cfg.Copilot.Model != tt.want {
				t.Errorf("copilot.model = %q, want %q", cfg.Copilot.Model, tt.want)
			}
		})
	}
}

func TestAgentCLIAndClaudeModelGetters(t *testing.T) {
	tests := []struct {
		name      string
		cfg       *Config
		wantCLI   string
		wantModel string
	}{
		{name: "unset falls back to the defaults", cfg: &Config{}, wantCLI: DefaultAgentCLI, wantModel: DefaultClaudeModel},
		{name: "configured values win", cfg: &Config{AgentCLI: "copilot", Claude: ClaudeConfig{Model: "opus"}}, wantCLI: "copilot", wantModel: "opus"},
		{name: "unsupported CLI falls back to the default", cfg: &Config{AgentCLI: "cursor"}, wantCLI: DefaultAgentCLI, wantModel: DefaultClaudeModel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.cfg.GetAgentCLI()); got != tt.wantCLI {
				t.Errorf("GetAgentCLI() = %q, want %q", got, tt.wantCLI)
			}
			if got := tt.cfg.ClaudeModel(); got != tt.wantModel {
				t.Errorf("ClaudeModel() = %q, want %q", got, tt.wantModel)
			}
		})
	}
}

func TestLoadFrom_AgentCLIDefaultsAndRoundTrip(t *testing.T) {
	tests := []struct {
		name      string
		yaml      string
		wantCLI   string
		wantModel string
	}{
		{name: "missing keys default to claude", yaml: "server_port: 9000\n", wantCLI: "claude", wantModel: DefaultClaudeModel},
		{name: "copilot is honoured", yaml: "agent_cli: copilot\n", wantCLI: "copilot", wantModel: DefaultClaudeModel},
		{name: "unsupported CLI is normalised", yaml: "agent_cli: cursor\nclaude:\n  model: sonnet\n", wantCLI: "claude", wantModel: "sonnet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom() error: %v", err)
			}
			if cfg.AgentCLI != tt.wantCLI || cfg.Claude.Model != tt.wantModel {
				t.Errorf("agent_cli=%q claude.model=%q, want %q / %q", cfg.AgentCLI, cfg.Claude.Model, tt.wantCLI, tt.wantModel)
			}
			if err := SaveTo(cfg, path); err != nil {
				t.Fatalf("SaveTo() error: %v", err)
			}
			reloaded, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("reload error: %v", err)
			}
			if reloaded.AgentCLI != tt.wantCLI || reloaded.Claude.Model != tt.wantModel {
				t.Errorf("round trip lost agent settings: %q / %q", reloaded.AgentCLI, reloaded.Claude.Model)
			}
		})
	}
}
