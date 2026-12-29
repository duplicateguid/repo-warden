package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/ui"
)

func pullAllRepos(ctx context.Context, repos []string) {
	succeeded, failed := 0, 0
	for repoPath := range untilDone(ctx, repos) {
		info, _ := git.GetRepoInfo(ctx, repoPath)
		name := repoPath
		if info != nil {
			name = info.Name
		}
		fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(name))
		if err := git.Pull(ctx, repoPath); err != nil {
			fmt.Println(ui.Error.Render("✗ FAILED"))
			fmt.Printf(indentedTwoColumnRowFormat, ui.Error.Render("✗"), err)
			failed++
		} else {
			fmt.Println(ui.Success.Render("✓ OK"))
			succeeded++
		}
	}

	fmt.Println()
	summary := fmt.Sprintf("  %s pulled, %s failed",
		ui.Success.Render(fmt.Sprintf("%d", succeeded)),
		ui.Error.Render(fmt.Sprintf("%d", failed)))
	fmt.Println(summary)
	fmt.Println()
}

func pullCmd() *cobra.Command {
	var all bool

	cmd := &cobra.Command{
		Use:   "pull [repo-name]",
		Short: "Pull one or all tracked repositories",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, handled, err := loadReposOrBanner()
			if err != nil || handled {
				return err
			}

			ctx := commandContext(cmd)
			if all {
				fmt.Println(ui.Banner())
				fmt.Println()
				printBanner(ui.Dim.Render("Pulling all tracked repositories..."))
				pullAllRepos(ctx, cfg.RepoPaths())
				return interruption(ctx)
			}

			if len(args) == 0 {
				return fmt.Errorf(errSpecifyRepo)
			}

			repoName := args[0]
			repoPath := cfg.FindRepo(repoName)
			if repoPath == "" {
				return fmt.Errorf(errRepoNotTracked, repoName)
			}

			fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(repoName))
			if err := git.Pull(ctx, repoPath); err != nil {
				fmt.Println(ui.Error.Render("✗ FAILED"))
				return err
			}
			fmt.Println(ui.Success.Render("✓ OK"))
			return nil
		},
	}

	cmd.Flags().BoolVar(&all, "all", false, "Pull all tracked repositories")
	return cmd
}
