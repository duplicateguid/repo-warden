package rebaseassist

import (
	"context"
	"fmt"
	"os"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	// agentShellName is the $0 given to the shell; the prompt follows it as $1,
	// so the shell never re-parses or expands the text of the prompt.
	agentShellName = "arcanum-rebase-agent"

	// maxOutputLine is the length from which a line without an end is passed on
	// in pieces.
	maxOutputLine = 64 * 1024
)

// runAgent runs the agent in the working tree of the job's rebase until it
// exits, ctx ends or it has taken longer than it may.
func (r *Resolver) runAgent(ctx context.Context, e *entry, agent Agent) error {
	bounded, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	cmd := agentCommand(bounded, e.job.Kept, agent)
	cmd.WaitDelay = r.waitDelay
	output := boundedexec.NewLineWriter(maxOutputLine, func(line string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		e.appendOutput(line)
	})
	cmd.Stdout = output
	cmd.Stderr = output // the same writer, so that os/exec gives both one pipe

	err := cmd.Run()
	output.Flush()
	if err != nil {
		return fmt.Errorf("running %s: %w", agent.CLI, boundedexec.StoppedAfter(ctx, r.timeout, err))
	}
	return nil
}

// agentCommand returns the command that runs the agent CLI on the rebase. The
// whole process group is stopped with ctx, and what the agent leaves in it when
// it exits, so that nothing goes on in the working tree while the rebase is
// accepted or rolled back. It is asked first, so that git removes its lock files.
func agentCommand(ctx context.Context, kept *git.KeptRebase, agent Agent) *boundedexec.Cmd {
	env := kept.Env()
	cmd := boundedexec.Command(ctx, shellenv.Path(),
		shellenv.Args(agentScript(env, agent), agentShellName, buildPrompt(kept))...,
	).TerminateFirst().EndGroup()
	cmd.Dir = kept.RepoPath
	cmd.Env = append(os.Environ(), env...)
	return cmd
}

// agentScript is what the shell runs. It sets env again, since a login shell
// reads the user's profile, which can export an editor of its own.
func agentScript(env []string, agent Agent) string {
	var script strings.Builder
	script.WriteString("export")
	for _, assignment := range env {
		script.WriteString(" " + shellenv.Quote(assignment))
	}
	script.WriteString("; " + agent.CLI.Command(agent.Model))
	return script.String()
}
