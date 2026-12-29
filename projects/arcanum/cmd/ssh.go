package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/ui"
)

func sshCmd() *cobra.Command {
	var all bool
	var dryRun bool

	cmd := &cobra.Command{
		Use:   "ssh [repo-name]",
		Short: "Switch origin remote from HTTPS to SSH",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf(config.ErrLoadFmt, err)
			}

			if len(cfg.Repos) == 0 {
				fmt.Println(ui.Banner())
				fmt.Println()
				fmt.Printf(singleLineFormat, ui.Warning.Render("No tracked repositories."))
				fmt.Printf(bannerLineFormat, ui.Dim.Render("Run 'arc scan <path>' to discover repos."))
				return nil
			}

			if all {
				return runSSHAll(commandContext(cmd), cfg, dryRun)
			}

			if len(args) == 0 {
				return fmt.Errorf("specify a repo name or use --all")
			}

			return runSSHSingle(commandContext(cmd), cfg, args[0], dryRun)
		},
	}

	cmd.Flags().BoolVar(&all, "all", false, "Switch all tracked repositories")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview changes without modifying remotes")
	return cmd
}

func runSSHAll(ctx context.Context, cfg *config.Config, dryRun bool) error {
	fmt.Println(ui.Banner())
	fmt.Println()
	if dryRun {
		fmt.Printf(bannerLineFormat, ui.Dim.Render("Previewing HTTPS → SSH conversion for all repos..."))
	} else {
		fmt.Printf(bannerLineFormat, ui.Dim.Render("Switching HTTPS → SSH for all repos..."))
	}

	switched, skipped, failed := 0, 0, 0
	for repoPath := range untilDone(ctx, cfg.RepoPaths()) {
		s, sk, f := convertOneRepo(ctx, repoPath, dryRun)
		switched += s
		skipped += sk
		failed += f
	}

	fmt.Println()
	label := "switched"
	if dryRun {
		label = "would switch"
	}
	summary := fmt.Sprintf("  %s %s, %s skipped, %s failed",
		ui.Success.Render(fmt.Sprintf("%d", switched)),
		label,
		ui.Dim.Render(fmt.Sprintf("%d", skipped)),
		ui.Error.Render(fmt.Sprintf("%d", failed)))
	fmt.Println(summary)
	fmt.Println()
	return interruption(ctx)
}

// convertOneRepo handles a single repo within an --all run, returning the
// switched/skipped/failed deltas (exactly one is 1).
func convertOneRepo(ctx context.Context, repoPath string, dryRun bool) (switched, skipped, failed int) {
	info, _ := git.GetRepoInfo(ctx, repoPath)
	name := repoPath
	if info != nil {
		name = info.Name
	}

	remoteURL, err := git.GetRemoteURL(ctx, repoPath)
	if err != nil {
		fmt.Printf(threeColumnRowFormat, ui.Dim.Render("•"), ui.Bold.Render(name), ui.Dim.Render("no remote"))
		return 0, 1, 0
	}

	if git.DetectProtocol(remoteURL) != git.ProtocolHTTPS {
		fmt.Printf(threeColumnRowFormat, ui.Dim.Render("•"), ui.Bold.Render(name), ui.Success.Render("already SSH"))
		return 0, 1, 0
	}

	sshURL, err := git.ConvertHTTPSToSSH(remoteURL)
	if err != nil {
		fmt.Printf(threeColumnRowFormat, ui.Dim.Render("•"), ui.Bold.Render(name), ui.Error.Render("✗ "+err.Error()))
		return 0, 0, 1
	}

	if dryRun {
		fmt.Printf(twoColumnRowFormat, ui.Dim.Render("•"), ui.Bold.Render(name))
		fmt.Printf(indentedTwoColumnRowFormat, ui.Dim.Render("from:"), ui.Warning.Render(remoteURL))
		fmt.Printf(indentedTwoColumnRowFormat, ui.Dim.Render("  to:"), ui.Success.Render(sshURL))
		return 1, 0, 0
	}

	fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(name))
	if _, err := git.SwitchOriginToSSH(ctx, repoPath); err != nil {
		fmt.Println(ui.Error.Render("✗ " + err.Error()))
		return 0, 0, 1
	}
	fmt.Println(ui.Success.Render("✓ → " + sshURL))
	return 1, 0, 0
}

func runSSHSingle(ctx context.Context, cfg *config.Config, repoName string, dryRun bool) error {
	repoPath := cfg.FindRepo(repoName)
	if repoPath == "" {
		return fmt.Errorf("repository %q not found in tracked repos", repoName)
	}

	remoteURL, err := git.GetRemoteURL(ctx, repoPath)
	if err != nil {
		return fmt.Errorf("getting remote URL: %w", err)
	}

	sshURL, convErr := git.ConvertHTTPSToSSH(remoteURL)

	if dryRun {
		if convErr != nil {
			fmt.Printf(twoColumnRowFormat, ui.Bold.Render(repoName), ui.Dim.Render("(no conversion needed)"))
			fmt.Printf(indentedTwoColumnRowFormat, ui.Dim.Render("current:"), ui.Success.Render(remoteURL))
		} else {
			fmt.Printf(singleLineFormat, ui.Bold.Render(repoName))
			fmt.Printf(indentedTwoColumnRowFormat, ui.Dim.Render("from:"), ui.Warning.Render(remoteURL))
			fmt.Printf(indentedTwoColumnRowFormat, ui.Dim.Render("  to:"), ui.Success.Render(sshURL))
		}
		return nil
	}

	fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(repoName))
	newURL, err := git.SwitchOriginToSSH(ctx, repoPath)
	if err != nil {
		fmt.Println(ui.Error.Render("✗ " + err.Error()))
		return err
	}
	fmt.Println(ui.Success.Render("✓ → " + newURL))
	return nil
}
