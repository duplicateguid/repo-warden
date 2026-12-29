package config

import (
	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/copilotmodels"
)

// ClaudeConfig holds the Claude CLI settings arcanum uses when it drives agent
// workflows on the user's behalf.
type ClaudeConfig struct {
	// Model is passed to the Claude CLI as --model: an alias such as "opus" or
	// "sonnet", or a full model id. "default" passes no flag at all, leaving
	// the choice to the CLI's own configuration.
	Model string `yaml:"model,omitempty" json:"model" ts:",optional"`
}

// DefaultAgentCLI is the agent CLI used when none is configured.
const DefaultAgentCLI = string(agentcli.Default)

// DefaultClaudeModel is the Claude model used when none is configured.
const DefaultClaudeModel = agentcli.ClaudeDefaultModel

// GetAgentCLI returns the configured agent CLI, falling back to the default
// when it is unset or names an unsupported CLI.
func (c *Config) GetAgentCLI() agentcli.CLI {
	return agentcli.Normalize(c.AgentCLI)
}

// ClaudeModel returns the configured Claude model, falling back to the default
// when unset.
func (c *Config) ClaudeModel() string {
	if c.Claude.Model == "" {
		return DefaultClaudeModel
	}
	return c.Claude.Model
}

// CopilotConfig holds the Copilot CLI settings arcanum uses when it drives
// agent workflows on the user's behalf.
type CopilotConfig struct {
	// Model is the AI model arcanum passes to the Copilot CLI when it drives
	// agent workflows. It must be one of the models the installed CLI actually
	// offers; "auto" delegates the choice to the CLI. A model that is no longer
	// offered is auto-corrected at runtime to the newest model in the same
	// family.
	Model string `yaml:"model,omitempty" json:"model" ts:",optional"`
}

// DefaultCopilotModel is the model used when none is configured. Agent work
// such as CVE remediation benefits from a high-capability model, so this pins
// one rather than deferring to "auto".
const DefaultCopilotModel = copilotmodels.Default

// CopilotModel returns the configured Copilot model, falling back to the
// default when unset.
func (c *Config) CopilotModel() string {
	if c.Copilot.Model == "" {
		return DefaultCopilotModel
	}
	return c.Copilot.Model
}
