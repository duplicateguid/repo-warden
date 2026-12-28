package cmd

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/parallel"
	"udit.ca/arcanum/internal/ui"
)

type repoRow struct {
	name    string
	branch  string
	status  string
	ahead   int
	behind  int
	changes int
	err     error
}

func collectRepoRows(ctx context.Context, repos []string) ([]repoRow, map[string]int) {
	// Fan out per-repo git info gathering; GetRepoInfo spawns several git
	// subprocesses per repo, so a serial loop serializes the slowest ones.
	// Results are index-ordered, so table output ordering is unchanged.
	gathered := parallel.Map(repos, func(_ int, repoPath string) repoRow {
		info, err := git.GetRepoInfo(ctx, repoPath)
		if err != nil {
			return repoRow{name: filepath.Base(repoPath), err: err}
		}
		return repoRow{
			name: info.Name, branch: info.Branch, status: string(info.Status),
			ahead: info.Ahead, behind: info.Behind, changes: info.UncommittedChanges,
		}
	})

	counts := map[string]int{}
	for _, row := range gathered {
		if row.err == nil {
			counts[row.status]++
		}
	}
	return gathered, counts
}

func renderSummaryBadges(counts map[string]int) string {
	// At most one badge per known status category.
	parts := make([]string, 0, 6)
	if c := counts["clean"]; c > 0 {
		parts = append(parts, ui.Success.Render(fmt.Sprintf("✓ %d clean", c)))
	}
	if c := counts["uncommitted"]; c > 0 {
		parts = append(parts, ui.Warning.Render(fmt.Sprintf("● %d uncommitted", c)))
	}
	if c := counts["ahead"]; c > 0 {
		parts = append(parts, ui.CyanText.Render(fmt.Sprintf("↑ %d ahead", c)))
	}
	if c := counts["behind"]; c > 0 {
		parts = append(parts, ui.Info.Render(fmt.Sprintf("↓ %d behind", c)))
	}
	if c := counts["diverged"]; c > 0 {
		parts = append(parts, ui.Accent.Render(fmt.Sprintf("⇅ %d diverged", c)))
	}
	if c := counts["conflict"]; c > 0 {
		parts = append(parts, ui.Error.Render(fmt.Sprintf("✗ %d conflict", c)))
	}
	return strings.Join(parts, ui.Dim.Render("  ·  "))
}

func buildStatusTable(rows []repoRow) *table.Table {
	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(ui.Cyan).
		Padding(0, 1)

	cellStyle := lipgloss.NewStyle().
		Foreground(ui.FgPrimary).
		Padding(0, 1)

	t := table.New().
		Headers("NAME", "BRANCH", "STATUS", "↑", "↓", "Δ").
		BorderStyle(lipgloss.NewStyle().Foreground(ui.FgMuted)).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return headerStyle
			}
			return cellStyle
		})

	for _, r := range rows {
		if r.err != nil {
			t.Row(
				ui.Error.Render(r.name),
				ui.Dim.Render("—"),
				ui.Error.Render("error"),
				ui.Dim.Render("—"),
				ui.Dim.Render("—"),
				ui.Dim.Render("—"),
			)
			continue
		}

		ahead := ui.Dim.Render("·")
		if r.ahead > 0 {
			ahead = ui.CyanText.Render(fmt.Sprintf("%d", r.ahead))
		}
		behind := ui.Dim.Render("·")
		if r.behind > 0 {
			behind = ui.Info.Render(fmt.Sprintf("%d", r.behind))
		}
		changes := ui.Dim.Render("·")
		if r.changes > 0 {
			changes = ui.Warning.Render(fmt.Sprintf("%d", r.changes))
		}

		t.Row(
			ui.Bold.Render(r.name),
			ui.Accent.Render(r.branch),
			ui.StatusBadge(r.status),
			ahead,
			behind,
			changes,
		)
	}
	return t
}

func statusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show status of all tracked repositories",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, handled, err := loadReposOrBanner()
			if err != nil || handled {
				return err
			}

			fmt.Println(ui.Banner())
			fmt.Println()

			ctx := commandContext(cmd)
			rows, counts := collectRepoRows(ctx, cfg.RepoPaths())
			if err := interruption(ctx); err != nil {
				return err
			}

			fmt.Printf("  %s  %s\n\n",
				ui.Dim.Render(fmt.Sprintf("%d repositories", len(cfg.Repos))),
				renderSummaryBadges(counts))

			fmt.Println(buildStatusTable(rows).Render())
			fmt.Println()

			return nil
		},
	}
	return cmd
}
