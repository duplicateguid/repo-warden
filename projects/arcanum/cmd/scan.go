package cmd

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/scanner"
	"udit.ca/arcanum/internal/syncstate"
	"udit.ca/arcanum/internal/ui"
)

func contains(slice []string, s string) bool {
	for _, item := range slice {
		if item == s {
			return true
		}
	}
	return false
}

func renderScanResults(repos, removed, added []string) {
	repoStyle := lipgloss.NewStyle().Foreground(ui.FgPrimary)
	newBadge := lipgloss.NewStyle().
		Foreground(ui.BgDark).Background(ui.Green).Bold(true).Padding(0, 1).Render("NEW")
	goneBadge := lipgloss.NewStyle().
		Foreground(ui.BgDark).Background(ui.Red).Bold(true).Padding(0, 1).Render("GONE")

	for _, repoPath := range repos {
		marker := ui.Dim.Render("  •")
		if contains(added, repoPath) {
			fmt.Printf("%s %s %s\n", marker, repoStyle.Render(repoPath), newBadge)
		} else {
			fmt.Printf("%s %s\n", marker, repoStyle.Render(repoPath))
		}
	}

	for _, repoPath := range removed {
		marker := ui.Dim.Render("  •")
		fmt.Printf("%s %s %s\n", marker, ui.Dim.Render(repoPath), goneBadge)
	}
}

func scanCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "scan <path>",
		Short: "Recursively discover git repositories under a directory",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			scanPath := config.ExpandPath(args[0])

			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf(config.ErrLoadFmt, err)
			}

			fmt.Println(ui.Banner())
			fmt.Println()
			fmt.Printf("  %s %s\n\n",
				ui.Dim.Render("Scanning"),
				ui.CyanText.Render(scanPath))

			repos, err := scanner.Scan(scanPath)
			if err != nil {
				return fmt.Errorf("scanning: %w", err)
			}

			var added []string
			for _, repoPath := range repos {
				if cfg.AddRepo(repoPath) {
					added = append(added, repoPath)
				}
			}

			removed := cfg.PruneReposUnder(scanPath, repos)
			// Remember the root so the dashboard's "Scan for Repos" rescans it.
			cfg.AddScanRoot(scanPath)

			if err := config.Save(cfg); err != nil {
				return fmt.Errorf("saving config: %w", err)
			}
			syncstate.NewStore().Forget(removed...)

			renderScanResults(repos, removed, added)

			fmt.Println()
			summary := fmt.Sprintf("  Found %s repositories (%s new, %s removed)",
				ui.CyanText.Render(fmt.Sprintf("%d", len(repos))),
				ui.Success.Render(fmt.Sprintf("%d", len(added))),
				ui.Error.Render(fmt.Sprintf("%d", len(removed))))
			fmt.Println(summary)
			fmt.Println()

			return nil
		},
	}
	return cmd
}
