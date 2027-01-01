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
	s.readConfig(func() { cli = s.cfg.GetAgentCLI() })
	return security.FixAgent{CLI: cli, Model: s.agentModel(cli)}
}

// agentModel is the model that is set for the CLI.
func (s *Server) agentModel(cli agentcli.CLI) string {
	if cli == agentcli.Copilot {
		return s.resolveCopilotModel()
	}
	return s.configuredModel(cli)
}

// configuredModel is agentModel without asking a CLI which models there are, which
// for Copilot takes a run of it with the user's whole setup. A retired model is
// therefore not replaced.
func (s *Server) configuredModel(cli agentcli.CLI) string {
	var model string
	s.readConfig(func() {
		if cli == agentcli.Copilot {
			model = s.cfg.CopilotModel()
			return
		}
		model = s.cfg.ClaudeModel()
	})
	return cli.SanitizeModel(model)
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
