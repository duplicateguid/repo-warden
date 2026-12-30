+++
title = "First Run"
description = "Scan your repositories, check their status and bring them up to date."
icon = "play_arrow"
draft = false
toc = true
weight = 120
tags = ["getting-started", "cli", "repositories", "scan", "sync"]
+++

## Scan for repositories

Point `arc` at a directory. It searches the tree for Git repositories and tracks each one:

```bash
arc scan ~/Git
```

The scan skips hidden directories, dependency and build directories such as `node_modules`, `vendor`, `target`, `dist` and `build`, and linked worktrees. It does not look for repositories inside another repository.

Run the same command again to pick up new clones. Tracked repositories under that directory that are no longer found are removed from the list; nothing is deleted from disk.

## Check status

```bash
arc status
```

The table shows each repository's name and branch, its status (clean, uncommitted, ahead, behind, diverged or conflict), the commits ahead and behind, and the number of changed files.

`arc status` reads what is on disk and does not contact your remotes. To fetch them first, and fast-forward every local branch that can be, run:

```bash
arc refresh
```

## Pull

Fetch, prune and pull one repository by its directory name, or all of them:

```bash
arc pull my-project
arc pull --all
```

## Sync

`arc sync` goes further than a pull:

- On the default branch, it fetches and fast-forwards.
- On a branch that was deleted on the remote after its pull request merged, it switches to the default branch, deletes the local branch and fast-forwards.
- On any other branch with a remote counterpart, it takes in your collaborators' commits, rebases onto the default branch and **pushes** with `--force-with-lease`.

Uncommitted changes stay where they are. If the branch cannot be updated with them in place, the repository is reported as blocked, with the files: commit, stash or discard them and sync again. Repositories in the middle of a rebase or merge, and branches with no upstream, are skipped. Preview first with `--dry-run`:

```bash
arc sync --all --dry-run
arc sync --all
arc sync my-project
```

With `worktree_auto_prune` enabled (it is off by default), a sync also removes landed and orphaned worktrees, including their git-ignored files.

The daemon also [scans repositories for vulnerabilities once a day](../../dashboard/repository-detail/#daily-scan), starting about a minute after it starts, and builds a golem repository that has no SBOMs yet. Turn that off with [`daily_scan`](../../configuration/repositories-and-sync/#daily_scan).

The [CLI Reference](../../cli-reference/) covers every command.

## Next

[Open the dashboard](../dashboard/).
