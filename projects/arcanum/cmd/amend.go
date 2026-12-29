package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/ui"
)

func amendCmd() *cobra.Command {
	var (
		all     bool
		noPush  bool
		message string
	)

	cmd := &cobra.Command{
		Use:   "amend [repo-name]",
		Short: "Stage all changes, amend the last commit, and force push",
		Long: `Stage all changes, amend the last commit, and force push with --force-with-lease.

By default, amends and pushes. Use --no-push to skip the push step.
Use --message to change the commit message.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, handled, err := loadReposOrBanner()
			if err != nil || handled {
				return err
			}

			push := !noPush
			ctx := commandContext(cmd)

			if all {
				fmt.Println(ui.Banner())
				fmt.Println()
				printBanner(ui.Dim.Render("Amending all repos with uncommitted changes..."))
				amendAllRepos(ctx, cfg.RepoPaths(), message, push)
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

			return amendOneRepo(ctx, repoPath, repoName, message, push)
		},
	}

	cmd.Flags().BoolVar(&all, "all", false, "Amend all repos with uncommitted changes")
	cmd.Flags().BoolVar(&noPush, "no-push", false, "Amend without pushing")
	cmd.Flags().StringVarP(&message, "message", "m", "", "New commit message (default: keep existing)")
	return cmd
}

func amendOneRepo(ctx context.Context, repoPath, name, message string, push bool) error {
	action := "Amending"
	if push {
		action = "Amending & pushing"
	}
	fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(name))

	if err := git.AmendAndPush(ctx, repoPath, message, push); err != nil {
		fmt.Println(ui.Error.Render("✗ FAILED"))
		return err
	}

	if push {
		fmt.Println(ui.Success.Render("✓ Amended & pushed"))
	} else {
		fmt.Println(ui.Success.Render("✓ Amended"))
	}
	_ = action
	return nil
}

func amendAllRepos(ctx context.Context, repos []string, message string, push bool) {
	amended, skipped, failed := 0, 0, 0
	for repoPath := range untilDone(ctx, repos) {
		info, err := git.GetRepoInfo(ctx, repoPath)
		if err != nil {
			skipped++
			continue
		}

		// Only amend repos that have uncommitted changes.
		if info.UncommittedChanges == 0 {
			skipped++
			continue
		}

		fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(info.Name))
		if git.AmendAndPush(ctx, repoPath, message, push) != nil {
			fmt.Println(ui.Error.Render("✗ FAILED"))
			failed++
		} else {
			if push {
				fmt.Println(ui.Success.Render("✓ Amended & pushed"))
			} else {
				fmt.Println(ui.Success.Render("✓ Amended"))
			}
			amended++
		}
	}

	fmt.Println()
	summary := fmt.Sprintf("  %s amended, %s skipped, %s failed",
		ui.Success.Render(fmt.Sprintf("%d", amended)),
		ui.Dim.Render(fmt.Sprintf("%d", skipped)),
		ui.Error.Render(fmt.Sprintf("%d", failed)))
	fmt.Println(summary)
	fmt.Println()
}
