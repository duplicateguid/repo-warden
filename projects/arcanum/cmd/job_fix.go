package cmd

import (
	"context"
	"fmt"
	"io"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/copilotmodels"
	"udit.ca/arcanum/internal/security"
)

// copilotModelsTimeout bounds asking the Copilot CLI which models it has.
const copilotModelsTimeout = 25 * time.Second

// jobFixer returns what makes the Fixer of a fix job, with the daemon's saved
// state and the agent of cfg. What it logs goes to out.
func jobFixer(ctx context.Context, cfg *config.Config, out io.Writer) func() *security.Fixer {
	return func() *security.Fixer {
		logf := func(format string, args ...any) {
			_, _ = fmt.Fprintf(out, "arc: "+format+"\n", args...)
		}
		store := security.NewStore()
		fixer := security.NewFixer(security.NewScanner(store, logf), store, logf)
		fixer.SetAgentProvider(func() security.FixAgent { return configuredFixAgent(ctx, cfg) })
		return fixer
	}
}

// configuredFixAgent is the agent CLI of cfg and its model. A Copilot model that
// is no longer offered is replaced for this run; saving that is the daemon's.
func configuredFixAgent(ctx context.Context, cfg *config.Config) security.FixAgent {
	cli := cfg.GetAgentCLI()
	if cli != agentcli.Copilot {
		return security.FixAgent{CLI: cli, Model: cfg.ClaudeModel()}
	}
	ctx, cancel := context.WithTimeout(ctx, copilotModelsTimeout)
	defer cancel()
	available, src := copilotmodels.NewLister().List(ctx)
	model, _ := copilotmodels.Effective(cfg.CopilotModel(), available, src)
	return security.FixAgent{CLI: cli, Model: model}
}
