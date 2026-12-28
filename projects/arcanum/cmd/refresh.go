package cmd

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/ui"
)

func refreshCmd() *cobra.Command {
	var dryRun bool

	cmd := &cobra.Command{
		Use:   "refresh [repo-name]",
		Short: "Fetch and fast-forward all branches",
		Long:  "Fetch all remotes and fast-forward every eligible local branch. Operates on all tracked repos, or a single repo if specified.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRefreshCommand(commandContext(cmd), args, dryRun)
		},
	}

	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show what would be updated without making changes")
	return cmd
}

func runRefreshCommand(ctx context.Context, args []string, dryRun bool) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf(config.ErrLoadFmt, err)
	}

	if len(cfg.Repos) == 0 {
		printNoRepos()
		return nil
	}

	repos, err := selectRefreshRepos(cfg, args)
	if err != nil {
		return err
	}

	printRefreshHeader(dryRun)
	if dryRun {
		previewRepos(ctx, repos)
		return interruption(ctx)
	}
	refreshRepos(ctx, repos)
	return interruption(ctx)
}

func selectRefreshRepos(cfg *config.Config, args []string) ([]string, error) {
	if len(args) == 0 {
		return cfg.RepoPaths(), nil
	}
	repoPath := cfg.FindRepo(args[0])
	if repoPath == "" {
		return nil, fmt.Errorf("repository %q not found", args[0])
	}
	return []string{repoPath}, nil
}

func printRefreshHeader(dryRun bool) {
	fmt.Println(ui.Banner())
	fmt.Println()
	if dryRun {
		printBanner(ui.Dim.Render("Dry run — no changes will be made; based on the last fetch"))
	}
}

func refreshRepos(ctx context.Context, repos []string) {
	runner := git.DefaultRunner()
	// Delegate the concurrent fan-out (and the keyed serialization of aliased
	// repositories) to refresh.RefreshAll so the CLI shares one implementation
	// with the dashboard/scheduler and its tests. Summary.Repos is in input
	// order, so printing stays deterministic.
	summary := refresh.RefreshAll(ctx, repos, runner)
	for i := range summary.Repos {
		result := summary.Repos[i]
		printRefreshResult(filepath.Base(result.Path), &result)
	}
}

func previewRepos(ctx context.Context, repos []string) {
	runner := git.DefaultRunner()
	for repoPath := range untilDone(ctx, repos) {
		printRefreshResult(filepath.Base(repoPath), refresh.PreviewRepo(ctx, repoPath, runner))
	}
}

func printRefreshResult(name string, result *refresh.RepoResult) {
	fmt.Printf(twoColumnRowFormat, ui.CyanText.Render("⟳"), ui.Bold.Render(name))
	if result.Error != "" {
		fmt.Printf(indentedTwoColumnRowFormat, ui.Error.Render("✗"), result.Error)
		return
	}

	for _, br := range result.Branches {
		printRefreshBranch(br)
	}
	fmt.Println()
}

func printRefreshBranch(br refresh.BranchResult) {
	switch br.Status {
	case refresh.StatusUpdated:
		fmt.Printf(refreshBranchRowFormat, ui.Success.Render("✓"), br.Name, ui.Dim.Render(br.Detail))
	case refresh.StatusUpToDate:
		fmt.Printf(refreshBranchRowFormat, ui.Dim.Render("·"), br.Name, ui.Dim.Render(br.Detail))
	case refresh.StatusSkipped:
		fmt.Printf(refreshBranchRowFormat, ui.Warning.Render("⚠"), br.Name, ui.Warning.Render(br.Detail))
	case refresh.StatusNoUpstream:
		fmt.Printf(refreshBranchRowFormat, ui.Dim.Render("-"), br.Name, ui.Dim.Render(br.Detail))
	case refresh.StatusError, refresh.StatusUnrestored:
		fmt.Printf(refreshBranchRowFormat, ui.Error.Render("✗"), br.Name, ui.Error.Render(br.Detail))
	}
}
