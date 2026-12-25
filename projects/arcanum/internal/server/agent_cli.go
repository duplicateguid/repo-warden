package server

import (
	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/security"
)

// resolveFixAgent returns the agent CLI and model the CVE fix workflow should
// invoke, read from the live config at the start of each run so a settings
// change applies without restarting the daemon.
//
// The Copilot catalogue is only consulted when Copilot is the selected CLI, so
// a Claude-only machine never shells out to a Copilot binary it may not have.
func (s *Server) resolveFixAgent() security.FixAgent {
	var cli agentcli.CLI
	var claudeModel string
	s.readConfig(func() {
		cli = s.cfg.GetAgentCLI()
		claudeModel = s.cfg.ClaudeModel()
	})
	if cli == agentcli.Copilot {
		return security.FixAgent{CLI: cli, Model: s.resolveCopilotModel()}
	}
	return security.FixAgent{CLI: cli, Model: cli.SanitizeModel(claudeModel)}
}

// applyAgentCLIConfig stores the submitted agent CLI, normalising an
// unsupported value to the default so a bad value can never be persisted.
func (s *Server) applyAgentCLIConfig(newCfg *config.Config) {
	s.cfg.AgentCLI = string(agentcli.Normalize(newCfg.AgentCLI))
}

// applyClaudeConfig stores the submitted Claude settings, rejecting a model
// identifier that is not shell-safe so a bad value can never be persisted.
func (s *Server) applyClaudeConfig(newCfg *config.Config) {
	s.cfg.Claude.Model = agentcli.Claude.SanitizeModel(newCfg.Claude.Model)
}
