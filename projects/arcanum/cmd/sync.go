package cmd

import (
	"context"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/ui"
)

func syncCmd() *cobra.Command {
	var (
		all    bool
		dryRun bool
	)

	cmd := &cobra.Command{
		Use:   "sync [repo-name]",
		Short: "Smart sync: refresh, clean merged branches, or rebase & push",
		Long: `Sync a repository using context-aware logic:

  • On the default branch (main/master/release/*): fetch with prune and fast-forward.
  • On a task branch whose PR was merged (remote deleted): auto-checkout the default
    branch, delete the stale local branch, and fast-forward.
  • On a task branch with an active remote: first rebase onto origin/<branch> if
    collaborators pushed to it (a conflict skips the repo and pushes nothing), then
    rebase onto the default branch and push with --force-with-lease pinned to the
    fetched remote commit. Nothing is pushed when the branch already matches the remote.

Uncommitted changes to tracked files are stashed when the branch has to move, and
restored afterwards. If they conflict with the update, the result starts with ⚠
and names the stash that keeps them. Untracked files stay where they are.
Skips repos with an active rebase or merge, task branches with no upstream, and
a rebase that could lose something uncommitted.

With worktree_auto_prune on, each synced repository then has its landed and
orphaned worktrees removed, along with their git-ignored files.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, handled, err := loadReposOrBanner()
			if err != nil || handled {
				return err
			}

			ctx := commandContext(cmd)
			if all {
				fmt.Println(ui.Banner())
				fmt.Println()
				printBanner(ui.Dim.Render("Syncing all tracked repositories..."))
				synced, failed := syncAllRepos(ctx, cfg.RepoPaths(), dryRun)
				autoPruneAfterSync(ctx, cfg, synced, failed, dryRun)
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

			ok, err := syncOneRepo(ctx, repoPath, repoName, dryRun)
			if err != nil {
				autoPruneAfterSync(ctx, cfg, nil, []string{repoPath}, dryRun)
				return err
			}
			synced, failed := []string{repoPath}, []string(nil)
			if !ok {
				synced, failed = nil, synced
			}
			autoPruneAfterSync(ctx, cfg, synced, failed, dryRun)
			if !ok {
				return interruption(ctx)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&all, "all", false, "Sync all tracked repositories")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show what would happen without doing it")
	return cmd
}

// syncSucceeded reports whether a repository is as the sync should leave it. One
// that was skipped is.
func syncSucceeded(result *git.SyncResult) bool {
	return result.Status != git.SyncStatusFailed && result.Status != git.SyncStatusUnrestored
}

func printSyncResult(result *git.SyncResult) {
	switch result.Status {
	case git.SyncStatusSynced, git.SyncStatusUnchanged:
		fmt.Println(ui.Success.Render("✓ " + result.Detail))
	case git.SyncStatusCleaned:
		fmt.Println(ui.CyanText.Render("♻ " + result.Detail))
	case git.SyncStatusSkipped:
		fmt.Println(ui.Warning.Render("⏭ " + result.Detail))
	case git.SyncStatusUnrestored:
		fmt.Println(ui.Error.Render("⚠ " + result.Detail))
	case git.SyncStatusFailed:
		fmt.Println(ui.Error.Render("✗ " + result.Detail))
	}
}

// syncOneRepo syncs one repository. ok is false when the sync failed, or left
// uncommitted changes in a stash.
func syncOneRepo(ctx context.Context, repoPath, name string, dryRun bool) (ok bool, err error) {
	if dryRun {
		return true, dryRunSync(ctx, repoPath, name)
	}

	fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(name))
	result, err := git.SyncRepo(ctx, repoPath)
	if err != nil {
		fmt.Println(ui.Error.Render("✗ ERROR"))
		return false, err
	}

	printSyncResult(result)
	return syncSucceeded(result), nil
}

func dryRunSync(ctx context.Context, repoPath, name string) error {
	fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(name))

	if git.IsRebaseInProgress(ctx, repoPath) {
		fmt.Println(ui.Warning.Render("⏭ would skip: rebase in progress"))
		return nil
	}

	defaultBranch, defaultErr := git.GetDefaultBranch(ctx, repoPath)
	currentBranch, currentErr := git.GetCurrentBranch(ctx, repoPath)
	onDefault := defaultErr == nil && currentErr == nil && currentBranch == defaultBranch
	// A real sync fast-forwards the default branch without asking for an upstream.
	if !onDefault && !git.HasUpstream(ctx, repoPath) {
		fmt.Println(ui.Warning.Render("⏭ would skip: no upstream"))
		return nil
	}
	if defaultErr != nil {
		fmt.Println(ui.Error.Render("✗ cannot determine default branch"))
		return nil
	}
	detail := fmt.Sprintf("✓ would rebase onto origin/%s & push", defaultBranch)
	if onDefault {
		detail = fmt.Sprintf("✓ would fast-forward %s", defaultBranch)
	}
	if git.HasUncommittedChanges(ctx, repoPath) {
		detail += " (auto-stash if needed)"
	}
	fmt.Println(ui.Success.Render(detail))
	return nil
}

// syncAllRepos syncs every repository and returns the paths of those synced and
// of those that failed. Both are empty on a dry run.
func syncAllRepos(ctx context.Context, repos []string, dryRun bool) (ok, notOK []string) {
	counts := map[string]int{}
	for repoPath := range untilDone(ctx, repos) {
		info, err := git.GetRepoInfo(ctx, repoPath)
		if err != nil {
			counts[git.SyncStatusSkipped]++
			notOK = append(notOK, repoPath)
			continue
		}

		if dryRun {
			dryRunSync(ctx, repoPath, info.Name)
			continue
		}

		fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(info.Name))
		result, err := git.SyncRepo(ctx, repoPath)
		if err != nil {
			fmt.Println(ui.Error.Render("✗ ERROR: " + err.Error()))
			counts[git.SyncStatusFailed]++
			notOK = append(notOK, repoPath)
			continue
		}
		printSyncResult(result)
		counts[result.Status]++
		if syncSucceeded(result) {
			ok = append(ok, repoPath)
		} else {
			notOK = append(notOK, repoPath)
		}
	}

	if !dryRun {
		fmt.Println()
		fmt.Println("  " + syncSummary(counts))
		fmt.Println()
	}
	return ok, notOK
}

// syncSummary renders how many repositories ended with each status.
func syncSummary(counts map[string]int) string {
	summary := fmt.Sprintf("%s synced, %s cleaned, %s unchanged, %s skipped, %s failed",
		ui.Success.Render(strconv.Itoa(counts[git.SyncStatusSynced])),
		ui.CyanText.Render(strconv.Itoa(counts[git.SyncStatusCleaned])),
		ui.Dim.Render(strconv.Itoa(counts[git.SyncStatusUnchanged])),
		ui.Dim.Render(strconv.Itoa(counts[git.SyncStatusSkipped])),
		ui.Error.Render(strconv.Itoa(counts[git.SyncStatusFailed])))
	if unrestored := counts[git.SyncStatusUnrestored]; unrestored > 0 {
		summary += fmt.Sprintf(", %s with uncommitted changes left in a stash", ui.Error.Render(strconv.Itoa(unrestored)))
	}
	return summary
}
