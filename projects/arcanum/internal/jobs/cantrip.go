package jobs

import (
	"context"
	"encoding/json"
	"fmt"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/cantrip"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/shellenv"
)

// CantripInput is the input of a KindCantrip job. It names the cantrip, and does
// not hold its command: that is read from the configuration when the job runs.
type CantripInput struct {
	Name string `json:"name"`
}

// FindCantrip returns the configured or bundled cantrip with a name.
type FindCantrip func(name string) (config.Cantrip, bool)

// jobCantrip returns the cantrip of a job, if it may run as one. Whether its
// condition holds is not asked here, since that runs a program.
func jobCantrip(rec *Record, find FindCantrip) (config.Cantrip, error) {
	var input CantripInput
	if err := json.Unmarshal(rec.Input, &input); err != nil {
		return config.Cantrip{}, fmt.Errorf("reading the cantrip: %w", err)
	}
	if rec.RepoPath == "" {
		return config.Cantrip{}, fmt.Errorf("%w: a cantrip needs a repository", ErrNotAllowed)
	}
	var c config.Cantrip
	found := false
	if find != nil {
		c, found = find(input.Name)
	}
	switch {
	case !found:
		return c, fmt.Errorf("%w: there is no cantrip %q", ErrNotAllowed, input.Name)
	case c.Detach:
		return c, fmt.Errorf("%w: cantrip %q is detached", ErrNotAllowed, input.Name)
	case !cantrip.MatchesRepo(c.Repos, rec.RepoPath):
		return c, errNotForRepo(input.Name)
	}
	if err := cantrip.ValidateCantrip(c); err != nil {
		return c, fmt.Errorf("%w: %w", ErrNotAllowed, err)
	}
	return c, nil
}

func errNotForRepo(name string) error {
	return fmt.Errorf("%w: cantrip %q does not apply to the repository", ErrNotAllowed, name)
}

func checkCantrip(rec *Record, find FindCantrip) error {
	_, err := jobCantrip(rec, find)
	return err
}

func runCantrip(ctx context.Context, run *Run) error {
	c, err := jobCantrip(run.rec, run.runner.cantrips)
	if err != nil {
		return err
	}
	env := shellenv.CommandEnv(shellenv.ExpandedPath())
	// Under ForService, so that a stop of the job ends the condition too.
	command, ok, err := cantrip.Prepare(cantrip.ForService(ctx), c, run.dir(), env)
	switch {
	case err != nil:
		return err
	case !ok:
		return errNotForRepo(run.rec.Label)
	}
	limited, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	err = run.Exec(limited, func(ctx context.Context) *boundedexec.Cmd {
		// A login shell, as for a cantrip that runs in the daemon.
		cmd := boundedexec.Command(ctx, shellenv.Path(), shellenv.Args(command)...)
		cmd.Dir, cmd.Env = run.dir(), env
		return cmd
	})
	return boundedexec.StoppedAfter(ctx, commandTimeout, err)
}
