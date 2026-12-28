+++
title = "arc sync"
description = "Context-aware sync for default, merged and task branches."
icon = "sync"
draft = false
toc = true
weight = 270
tags = ["cli", "git", "sync", "worktrees"]
+++

## `arc sync [repo-name] [--all] [--dry-run]`

Picks the right update for the branch each repository is on. Unlike [`arc pull`](../pull/), it can rebase, force push (with a lease) and delete merged branches.

{{< cli "sync-all" >}}

```bash
arc sync atlas-api       # one repository
```

| Argument / Flag | Description |
|-----------------|-------------|
| `repo-name` | Repository to sync |
| `--all` | Sync every tracked repository |
| `--dry-run` | Report without changing anything (see [dry run](#dry-run)) |

One of `repo-name` or `--all` is required.

## What it does

| Situation | Action |
|-----------|--------|
| On the default branch | `fetch --all --prune`, then `merge --ff-only` |
| On a task branch whose remote branch was deleted (merged) | Check out the default branch, delete the local branch, `merge --ff-only` |
| On a task branch with a remote branch | Fetch, rebase onto `origin/<branch>` if others pushed to it, rebase onto `origin/<default>`, push with `--force-with-lease=<branch>:<fetched sha>` |

The default branch is the one `origin/HEAD` points to, or `main` or `master` if that is not set.

A remote with `skipFetchAll` set is fetched by name when it is `origin` or the one the branch tracks. `arc pull` and `arc refresh` do the same for the tracked one.

A branch counts as merged when it was pushed before and its remote branch no longer exists after the fetch. A branch that was never pushed is left alone (`no upstream branch`). If the default branch cannot be fast-forwarded after the clean-up, it is reset to the remote only when it holds no commits of its own; otherwise it is left as it is and the result says so.

## Submodules

When git's [`submodule.recurse`](https://git-scm.com/docs/git-config#Documentation/git-config.txt-submodulerecurse) is on, submodules are checked out at the commits the updated branch records, as `git pull` does. This also holds for `arc pull` and for the checked-out branch in `arc refresh`.

- A submodule that you moved to another commit, or never checked out, is left as it is. One that the update adds is cloned.
- Uncommitted edits in a submodule are kept. If they are in the way, or a commit cannot be fetched, the repository is updated but reported as failed, with the reason. Run `git submodule update --init --recursive` once that is solved: the next sync takes the submodule for one you moved.

With the setting off, which is git's default, submodules are not touched.

## Safety checks

- Uncommitted changes, including untracked files, are stashed before the sync and restored afterwards. The stash is shared by all worktrees of a repository, so each sync restores its own entry, whatever else is pushed meanwhile. Edits inside submodules are not stashed and stay in place.
- Repositories with a rebase or merge in progress are skipped, as are task branches with no upstream.
- Branches whose push target is not `origin/<branch>` (for example through `pushRemote` or `remote.pushDefault`) are skipped before anything changes.
- Commits that others pushed to your branch are rebased in first. On a conflict the repository is skipped as `diverged from origin/<branch>; resolve manually` and nothing is pushed. A remote tip that this clone pushed itself (for example after `arc amend --no-push`) counts as your own rewrite and is pushed over.
- A remote commit that looks like an older version of your own work (once in this clone's history, or with the same author and author date as a local commit) is never rebased onto; the repository is skipped with the same message.
- A local merge commit that carries its own changes (conflict resolution, `--no-commit` edits) is not rebased away; the repository is skipped.
- A conflicting rebase is aborted and the original state restored. A failed push also reverts to the pre-rebase state.
- A sync that is interrupted, or that meets a [time limit](../../cli-reference/#time-limits-and-interrupts), aborts its rebase and restores your changes like any other failure. The next sync starts over. If the changes cannot be restored then, the error names the stash that holds them.
- Nothing is pushed if the branch already matches the remote.
- If a push times out after the remote accepted it, the next sync reports the branch as diverged. Once you have confirmed the remote tip is yours, reset the local branch to `origin/<branch>`.

## Dry run

`--dry-run` does not fetch, so it cannot predict what a fetch would change. It reports `would fast-forward <default>` for a repository on the default branch and `would rebase onto origin/<default> & push` for one on a task branch. It reports `would skip` for a rebase in progress or a task branch with no upstream. Repositories with uncommitted changes are marked `(will auto-stash)`.

{{< cli "sync-dry-run" >}}

## Worktree clean-up (prune)

With [`worktree_auto_prune`](../../configuration/worktrees-and-familiars/) on (off by default), each successfully synced repository then has its landed and orphaned worktrees removed, by the same rules as the [prune](../../plugins/familiars/#what-prune-keeps) on the dashboard.

{{< cli "sync-one" >}}

> **Warning:** A removed worktree takes its git-ignored files (build output, a local `.env`) with it.

If the live agent sessions, or the worktrees of another tracked repository, cannot all be read, nothing is removed. A repository whose sync failed is not pruned, and that is reported. `--dry-run` removes nothing.

The dashboard server's scheduled auto-sync (`refresh_interval`) prunes the same way after it syncs, except for repositories in `auto_sync_excluded_repos`, and logs the same lines. A manual refresh, **Sync all** on the dashboard and `arc refresh` never remove worktrees.

## Results

| Line starts with | Meaning |
|------------------|---------|
| `✓` | Updated, or already up to date |
| `♻` | Merged branch removed |
| `⏭` | Skipped, with the reason |
| `✗` | Failed and restored, with the reason |
