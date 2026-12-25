package cmd

import (
	"fmt"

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
