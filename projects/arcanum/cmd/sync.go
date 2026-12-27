package cmd

import (
	"fmt"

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

Uncommitted changes are stashed before the sync and restored afterwards.
Skips repos with an active rebase or merge, and task branches with no upstream.

With worktree_auto_prune on, each synced repository then has its landed and
orphaned worktrees removed, along with their git-ignored files.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, handled, err := loadReposOrBanner()
			if err != nil || handled {
				return err
			}

			if all {
				fmt.Println(ui.Banner())
				fmt.Println()
				printBanner(ui.Dim.Render("Syncing all tracked repositories..."))
				synced, failed := syncAllRepos(cfg.RepoPaths(), dryRun)
				autoPruneAfterSync(cfg, synced, failed, dryRun)
				return nil
			}

			if len(args) == 0 {
				return fmt.Errorf(errSpecifyRepo)
			}

			repoName := args[0]
			repoPath := cfg.FindRepo(repoName)
			if repoPath == "" {
				return fmt.Errorf(errRepoNotTracked, repoName)
			}

			ok, err := syncOneRepo(repoPath, repoName, dryRun)
			if err != nil {
				autoPruneAfterSync(cfg, nil, []string{repoPath}, dryRun)
				return err
			}
			synced, failed := []string{repoPath}, []string(nil)
			if !ok {
				synced, failed = nil, synced
			}
			autoPruneAfterSync(cfg, synced, failed, dryRun)
			return nil
		},
	}

	cmd.Flags().BoolVar(&all, "all", false, "Sync all tracked repositories")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show what would happen without doing it")
	return cmd
}

// syncOneRepo syncs one repository. ok is false when the sync failed.
func syncOneRepo(repoPath, name string, dryRun bool) (ok bool, err error) {
	if dryRun {
		return true, dryRunSync(repoPath, name)
	}

	fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(name))
	result, err := git.SyncRepo(repoPath)
	if err != nil {
		fmt.Println(ui.Error.Render("✗ ERROR"))
		return false, err
	}

	switch result.Status {
	case git.SyncStatusSynced:
		fmt.Println(ui.Success.Render("✓ " + result.Detail))
	case git.SyncStatusCleaned:
		fmt.Println(ui.CyanText.Render("♻ " + result.Detail))
	case git.SyncStatusSkipped:
		fmt.Println(ui.Warning.Render("⏭ " + result.Detail))
	case git.SyncStatusFailed:
		fmt.Println(ui.Error.Render("✗ " + result.Detail))
	}
	return result.Status != git.SyncStatusFailed, nil
}

func dryRunSync(repoPath, name string) error {
	fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(name))

	if git.IsRebaseInProgress(repoPath) {
		fmt.Println(ui.Warning.Render("⏭ would skip: rebase in progress"))
		return nil
	}

	defaultBranch, defaultErr := git.GetDefaultBranch(repoPath)
	currentBranch, currentErr := git.GetCurrentBranch(repoPath)
	onDefault := defaultErr == nil && currentErr == nil && currentBranch == defaultBranch
	// A real sync fast-forwards the default branch without asking for an upstream.
	if !onDefault && !git.HasUpstream(repoPath) {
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
	if git.HasUncommittedChanges(repoPath) {
		detail += " (will auto-stash)"
	}
	fmt.Println(ui.Success.Render(detail))
	return nil
}

// syncAllRepos syncs every repository and returns the paths of those synced and
// of those that failed. Both are empty on a dry run.
func syncAllRepos(repos []string, dryRun bool) (ok, notOK []string) {
	synced, cleaned, skipped, failed := 0, 0, 0, 0
	for _, repoPath := range repos {
		info, err := git.GetRepoInfo(repoPath)
		if err != nil {
			skipped++
			notOK = append(notOK, repoPath)
			continue
		}

		if dryRun {
			dryRunSync(repoPath, info.Name)
			continue
		}

		fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(info.Name))
		result, err := git.SyncRepo(repoPath)
		if err != nil {
			fmt.Println(ui.Error.Render("✗ ERROR: " + err.Error()))
			failed++
			notOK = append(notOK, repoPath)
			continue
		}
		if result.Status == git.SyncStatusFailed {
			notOK = append(notOK, repoPath)
		} else {
			ok = append(ok, repoPath)
		}

		switch result.Status {
		case git.SyncStatusSynced:
			fmt.Println(ui.Success.Render("✓ " + result.Detail))
			synced++
		case git.SyncStatusCleaned:
			fmt.Println(ui.CyanText.Render("♻ " + result.Detail))
			cleaned++
		case git.SyncStatusSkipped:
			fmt.Println(ui.Warning.Render("⏭ " + result.Detail))
			skipped++
		case git.SyncStatusFailed:
			fmt.Println(ui.Error.Render("✗ " + result.Detail))
			failed++
		}
	}

	if !dryRun {
		fmt.Println()
		summary := fmt.Sprintf("  %s synced, %s cleaned, %s skipped, %s failed",
			ui.Success.Render(fmt.Sprintf("%d", synced)),
			ui.CyanText.Render(fmt.Sprintf("%d", cleaned)),
			ui.Dim.Render(fmt.Sprintf("%d", skipped)),
			ui.Error.Render(fmt.Sprintf("%d", failed)))
		fmt.Println(summary)
		fmt.Println()
	}
	return ok, notOK
}
