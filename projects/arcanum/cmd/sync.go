package cmd

import (
	"context"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/syncstate"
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
    branch, delete the stale local branch, and fast-forward. The branch is kept,
    and the repository skipped, when it has commits that were never pushed, or when
    its branch on origin was gone before the sync, which then cannot tell.
  • On a task branch with an active remote: first rebase onto origin/<branch> if
    collaborators pushed to it (a conflict skips the repo and pushes nothing), then
    rebase onto the default branch and push with --force-with-lease pinned to the
    fetched remote commit. Nothing is pushed when the branch already matches the remote.

Uncommitted changes are never stashed or moved. With changes to tracked files a
branch is still fast-forwarded and pushed, unless the update changes the same
files. Where a rebase or the cleanup of a merged branch is needed, or where a file
that git does not track is in the way, the repository is reported as blocked, with
those files, which stay as they are. Commit, stash, discard or move them and sync
again: the dashboard shows the repository as blocked until a sync succeeds.
Skips repos with an active rebase or merge, and task branches with no upstream.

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
	switch result.Status {
	case git.SyncStatusFailed, git.SyncStatusBlocked:
		return false
	}
	return true
}

// syncRecorded syncs one repository and records whether it is blocked, which the
// daemon reads.
func syncRecorded(ctx context.Context, repoPath string) (*git.SyncResult, error) {
	result, err := git.SyncRepo(ctx, repoPath)
	if err == nil {
		syncstate.NewStore().Record(git.PathToID(repoPath), result)
	}
	return result, err
}

func printSyncResult(result *git.SyncResult) {
	switch result.Status {
	case git.SyncStatusSynced, git.SyncStatusUnchanged:
		fmt.Println(ui.Success.Render("✓ " + result.Detail))
	case git.SyncStatusCleaned:
		fmt.Println(ui.CyanText.Render("♻ " + result.Detail))
	case git.SyncStatusSkipped:
		fmt.Println(ui.Warning.Render("⏭ " + result.Detail))
	case git.SyncStatusFailed:
		fmt.Println(ui.Error.Render("✗ " + result.Detail))
	case git.SyncStatusBlocked:
		fmt.Println(ui.Error.Render("✗ blocked: " + result.Detail))
		printBlockedFiles(result.Blocked)
	}
}

// printBlockedFiles lists the files that block a sync.
func printBlockedFiles(block *git.SyncBlock) {
	if block == nil {
		return
	}
	printFiles(block.Files, block.FileCount)
}

// printFiles lists files, which are the first of count.
func printFiles(files []string, count int) {
	for _, file := range files {
		fmt.Println("      " + file)
	}
	if more := count - len(files); more > 0 {
		fmt.Println(ui.Dim.Render(fmt.Sprintf("      and %d more", more)))
	}
}

// syncOneRepo syncs one repository. ok is false when the sync failed or was
// blocked.
func syncOneRepo(ctx context.Context, repoPath, name string, dryRun bool) (ok bool, err error) {
	if dryRun {
		return true, dryRunSync(ctx, repoPath, name)
	}

	fmt.Printf(inlineProgressFormat, ui.Dim.Render("⟳"), ui.Bold.Render(name))
	result, err := syncRecorded(ctx, repoPath)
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
	fmt.Println(ui.Success.Render(detail))
	printMayBlock(ctx, repoPath, onDefault)
	return nil
}

// printMayBlock names the files that would block a sync, and says when.
func printMayBlock(ctx context.Context, repoPath string, onDefault bool) {
	when := "if it has to rebase, or changes these files"
	if onDefault {
		when = "if it changes these files"
	}
	uncommitted, err := git.UncommittedFiles(ctx, repoPath)
	printBlocker("uncommitted changes", when, uncommitted, err)
	hidden, err := git.AssumedUnchanged(ctx, repoPath)
	printBlocker("files marked assume-unchanged", when, hidden, err)
}

// printBlocker prints files unless there are none, or err when they are not known.
func printBlocker(what, when string, files []string, err error) {
	if err != nil {
		fmt.Println(ui.Error.Render("      " + err.Error()))
		return
	}
	if len(files) == 0 {
		return
	}
	fmt.Println(ui.Warning.Render(fmt.Sprintf("      would be blocked by %s %s:", what, when)))
	printFiles(files[:min(len(files), git.MaxBlockedFiles)], len(files))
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
		result, err := syncRecorded(ctx, repoPath)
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
	if blocked := counts[git.SyncStatusBlocked]; blocked > 0 {
		summary += fmt.Sprintf(", %s blocked", ui.Error.Render(strconv.Itoa(blocked)))
	}
	return summary
}
