package cmd

import (
	"context"
	"fmt"
	"iter"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/ui"
)

const (
	errRepoNotTracked  = "repository %q not found in tracked repos"
	errSpecifyRepo     = "specify a repo name or use --all"
	errCantripNotFound = "cantrip %q not found"

	singleLineFormat           = "  %s\n"
	bannerLineFormat           = "  %s\n\n"
	twoColumnRowFormat         = "  %s %s\n"
	threeColumnRowFormat       = "  %s %s %s\n"
	inlineProgressFormat       = "  %s %s "
	indentedTwoColumnRowFormat = "    %s %s\n"
	refreshBranchRowFormat     = "    %s %-20s %s\n"

	serviceLabel = "Service:"
)

func printBanner(msg string) { fmt.Printf(bannerLineFormat, msg) }

// loadReposOrBanner loads the config and, when no repositories are tracked,
// prints the standard "no repos" banner and returns handled=true so the caller
// can `return err` immediately (err is nil in that case). Shared by the repo
// subcommands (pull/sync/status/amend) whose RunE preambles were identical.
func loadReposOrBanner() (cfg *config.Config, handled bool, err error) {
	cfg, err = config.Load()
	if err != nil {
		return nil, false, fmt.Errorf(config.ErrLoadFmt, err)
	}

	if len(cfg.Repos) == 0 {
		fmt.Println(ui.Banner())
		fmt.Println()
		fmt.Printf(singleLineFormat, ui.Warning.Render(ui.MsgNoRepos))
		printBanner(ui.Dim.Render(ui.MsgRunScan))
		return cfg, true, nil
	}

	return cfg, false, nil
}

// commandContext is the context a command runs under. It ends on an interrupt
// (see Execute), and is never nil, not even for a command that a test runs by
// hand.
func commandContext(cmd *cobra.Command) context.Context {
	if ctx := cmd.Context(); ctx != nil {
		return ctx
	}
	return context.Background()
}

// untilDone yields the repositories in order, up to the end of ctx. After an
// interrupt every git command fails at once, so going on would report each
// remaining repository as failed.
func untilDone(ctx context.Context, repos []string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, repoPath := range repos {
			if ctx.Err() != nil || !yield(repoPath) {
				return
			}
		}
	}
}

// interruption is the error of a command that went over several repositories
// and was interrupted, and nil for one that was not.
func interruption(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("interrupted: %w", err)
	}
	return nil
}
