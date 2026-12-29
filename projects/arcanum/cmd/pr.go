package cmd

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/github"
	"udit.ca/arcanum/internal/ui"
)

func prCmd() *cobra.Command {
	var all bool

	cmd := &cobra.Command{
		Use:   "pr [repo-name]",
		Short: "Show GitHub PR status for tracked repositories",
		Long: `Show the GitHub pull request associated with the current branch of each
tracked repository. Requires the gh CLI to be installed and authenticated.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPRCommand(commandContext(cmd), args, all)
		},
	}

	cmd.Flags().BoolVar(&all, "all", false, "Show all repos, including those without PRs")
	return cmd
}

// ghPRReadTimeout bounds one `gh pr view`. internal/github sets no deadline, and
// its WaitDelay does not end a gh that never exits (see ADR 019). It is shorter
// than the server's ghReadContext, because somebody is watching this command and
// it runs once per repository.
const ghPRReadTimeout = 15 * time.Second

// prReadContext derives one call's deadline from the command's own context. That
// context ends on SIGINT and SIGTERM because Execute installs the signal
// handling, so Ctrl-C also stops a sweep that is slow but healthy.
// TestExecuteInstallsSignalAwareness guards that half.
func prReadContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		// cmd.Context() is never nil under Execute, but prCmd's RunE is also
		// reachable from a hand-built command in a test. Falling back keeps the
		// deadline rather than panicking on the nil.
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, ghPRReadTimeout)
}

func runPRCommand(ctx context.Context, args []string, all bool) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf(config.ErrLoadFmt, err)
	}

	if len(cfg.Repos) == 0 {
		printNoRepos()
		return nil
	}

	ghPath, err := exec.LookPath("gh")
	if err != nil {
		return fmt.Errorf("gh CLI not found in PATH; install it from https://cli.github.com")
	}

	if len(args) > 0 {
		return showNamedRepoPR(ctx, cfg, args[0], ghPath)
	}

	printAllRepoPRs(ctx, cfg, ghPath, all)
	return interruption(ctx)
}

func printNoRepos() {
	fmt.Println(ui.Banner())
	fmt.Println()
	fmt.Printf(singleLineFormat, ui.Warning.Render(ui.MsgNoRepos))
	printBanner(ui.Dim.Render(ui.MsgRunScan))
}

func showNamedRepoPR(ctx context.Context, cfg *config.Config, repoName, ghPath string) error {
	repoPath := cfg.FindRepo(repoName)
	if repoPath == "" {
		return fmt.Errorf(errRepoNotTracked, repoName)
	}
	return showRepoPR(ctx, repoPath, repoName, ghPath)
}

func printAllRepoPRs(ctx context.Context, cfg *config.Config, ghPath string, all bool) {
	fmt.Println(ui.Banner())
	fmt.Println()

	found := 0
	for repoPath := range untilDone(ctx, cfg.RepoPaths()) {
		if printRepoPR(ctx, repoPath, ghPath, all) {
			found++
		}
	}

	if found == 0 && !all && ctx.Err() == nil {
		fmt.Printf(singleLineFormat, ui.Dim.Render("No open pull requests found. Use --all to show all repos."))
	}
	fmt.Println()
}

func printRepoPR(ctx context.Context, repoPath, ghPath string, all bool) bool {
	info, err := git.GetRepoInfo(ctx, repoPath)
	if err != nil {
		return false
	}
	if !info.IsGitHub {
		printRepoPRStatus(all, info.Name, "not a GitHub repo", ui.Dim.Render)
		return false
	}
	// A deadline per repository rather than one across the sweep: a remote that
	// does not answer must not use up the time of the others.
	callCtx, cancel := prReadContext(ctx)
	defer cancel()
	pr, err := github.GetPRForBranch(callCtx, repoPath, info.Branch, ghPath, nil)
	if err != nil {
		fmt.Printf(threeColumnRowFormat, ui.Bold.Render(info.Name), ui.Dim.Render("·"), ui.Error.Render("error: "+err.Error()))
		return false
	}
	if pr == nil {
		printRepoPRStatus(all, info.Name, "No PR", ui.Dim.Render)
		return false
	}
	printPR(info.Name, pr)
	return true
}

func printRepoPRStatus(show bool, name, status string, render func(...string) string) {
	if !show {
		return
	}
	fmt.Printf(threeColumnRowFormat, ui.Bold.Render(name), ui.Dim.Render("·"), render(status))
}

func showRepoPR(ctx context.Context, repoPath, name, ghPath string) error {
	info, err := git.GetRepoInfo(ctx, repoPath)
	if err != nil {
		return fmt.Errorf("getting repo info: %w", err)
	}

	if !info.IsGitHub {
		fmt.Printf(threeColumnRowFormat, ui.Bold.Render(name), ui.Dim.Render("·"), ui.Dim.Render("not a GitHub repo"))
		return nil
	}

	callCtx, cancel := prReadContext(ctx)
	defer cancel()
	pr, err := github.GetPRForBranch(callCtx, repoPath, info.Branch, ghPath, nil)
	if err != nil {
		return fmt.Errorf("getting PR: %w", err)
	}
	if pr == nil {
		fmt.Printf(threeColumnRowFormat, ui.Bold.Render(name), ui.Dim.Render("·"), ui.Dim.Render("No PR for branch "+info.Branch))
		return nil
	}

	printPR(name, pr)
	return nil
}

func printPR(name string, pr *github.PRInfo) {
	state := formatPRState(pr.State)
	review := formatReviewDecision(pr.ReviewDecision)
	ci := formatCheckStatus(pr.CheckStatus)

	parts := []string{
		ui.Bold.Render(name),
		ui.CyanText.Render(fmt.Sprintf("#%d", pr.Number)),
		state,
	}
	if review != "" {
		parts = append(parts, review)
	}
	if ci != "" {
		parts = append(parts, ci)
	}
	parts = append(parts, ui.Dim.Render(truncate(pr.Title, 50)))

	fmt.Printf(singleLineFormat, strings.Join(parts, " · "))
}

func formatPRState(state string) string {
	switch state {
	case "OPEN":
		return ui.Success.Render("● Open")
	case "MERGED":
		return ui.Accent.Render("● Merged")
	case "CLOSED":
		return ui.Error.Render("● Closed")
	default:
		return ui.Dim.Render(state)
	}
}

func formatReviewDecision(decision string) string {
	switch decision {
	case "APPROVED":
		return ui.Success.Render("✓ Approved")
	case "CHANGES_REQUESTED":
		return ui.Error.Render("✗ Changes Requested")
	case "REVIEW_REQUIRED":
		return ui.Warning.Render("⏳ Review Required")
	default:
		return ""
	}
}

func formatCheckStatus(status string) string {
	switch status {
	case "pass":
		return ui.Success.Render("CI ✓")
	case "fail":
		return ui.Error.Render("CI ✗")
	case "pending":
		return ui.Warning.Render("CI ⏳")
	default:
		return ""
	}
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-1] + "…"
}
