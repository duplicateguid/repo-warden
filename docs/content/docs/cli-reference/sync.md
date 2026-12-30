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
arc sync atlas-api
```

- `arc sync atlas-api`: one repository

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
| On a task branch with a remote branch | Fetch, rebase onto `origin/<branch>` if others pushed to it, rebase onto `origin/<default>`, or fast-forward when there is no commit of yours to replay, push with `--force-with-lease=<branch>:<fetched sha>` |

The default branch is the one `origin/HEAD` points to, or `main` or `master` if that is not set.

A remote with `skipFetchAll` set is fetched by name when it is `origin` or the one the branch tracks. `arc pull` and `arc refresh` do the same for the tracked one.

A branch counts as merged when it was pushed before and its remote branch no longer exists after the fetch. A branch that was never pushed is left alone (`no upstream branch`). The clean-up deletes a merged branch even if it has commits that you never pushed: `git reflog` is then the way back to them. If the default branch has commits of its own, it is left as it is and the result says so.

## Submodules

When git's [`submodule.recurse`](https://git-scm.com/docs/git-config#Documentation/git-config.txt-submodulerecurse) is on, submodules are checked out at the commits the updated branch records, as `git pull` does. This also holds for `arc pull` and for the checked-out branch in `arc refresh`.

- A submodule that you moved to another commit, staged or not, or never checked out, is left as it is. One that the update adds is not cloned: run `git submodule update --init` for that.
- Uncommitted edits in a submodule are kept. If they are in the way, or a commit cannot be fetched, the repository is updated but reported as failed, with the reason. Run `git submodule update --recursive` once that is solved: the next sync takes the submodule for one you moved. Until then every sync ends with `not at the recorded commit, left as is:` and its path.

With the setting off, which is git's default, submodules are not touched.

## Safety checks

- [Uncommitted changes](#uncommitted-changes) are never stashed, moved or overwritten, with the [known exceptions](#known-problems). When they are in the way, the repository is blocked.
- Repositories with a rebase, merge, cherry-pick or revert in progress are skipped, as are task branches with no upstream.
- Branches whose push target is not `origin/<branch>` (for example through `pushRemote` or `remote.pushDefault`) are skipped before anything changes.
- Commits that others pushed to your branch are rebased in first. On a conflict the repository is skipped as `diverged from origin/<branch>; resolve manually` and nothing is pushed. A remote tip that this clone pushed itself (for example after `arc amend --no-push`) counts as your own rewrite and is pushed over.
- A remote commit that looks like an older version of your own work (once in this clone's history, or with the same author and author date as a local commit) is never rebased onto; the repository is skipped with the same message.
- A local merge commit that carries its own changes (conflict resolution, `--no-commit` edits) is not rebased away; the repository is skipped.
- A conflicting rebase is aborted and the branch put back. If git cannot abort it, for example because of a lock that another process left, the result says so and names the command that gets you back to the branch. A fast-forward to `origin/<branch>` that came before the rebase is kept. A failed push also reverts to the pre-rebase state, unless while the branch was pushed you committed, staged something, edited a file that the revert has to write, or wrote a new one that git does not track there (an ignored one included): the branch then stays rebased, and the result says so.
- Every rebase uses git's `ort` strategy, whatever `pull.twohead` says: with `pull.twohead=ours`, git would drop your commits as already upstream. It also ignores a submodule's `ignore` setting, with which git can drop a commit that only moves a submodule.
- A sync that is interrupted, or that meets a [time limit](../../cli-reference/#time-limits-and-interrupts), aborts its rebase like any other failure. The next sync starts over.
- Nothing is pushed if the branch already matches the remote.
- The daemon runs [one change at a time](../../api-reference/repositories/#one-change-at-a-time) on a repository. That does not reach this command, so a sync here can overlap one of the daemon's.
- If a push times out after the remote accepted it, the next sync reports the branch as diverged. Once you have confirmed the remote tip is yours, reset the local branch to `origin/<branch>`.

## Uncommitted changes

A sync does not put your changes aside. It does what git can do with them in place, and otherwise stops, names the files and leaves them to you. "Changes" are those to tracked files, staged or not.

| Checked-out branch | With uncommitted changes |
|--------------------|--------------------------|
| Nothing to bring in | `up to date`. Merges of the default branch into yours stay as they are, where a sync without changes would flatten them |
| Only commits to push | Pushed |
| Can be fast-forwarded | Fast-forwarded, or blocked if the update changes the same files |
| Has commits that must be rebased | Blocked |
| Merged, its remote branch deleted | Blocked, since the changes belong to that branch |

A blocked sync pushes nothing, and leaves your files, the index and the branch as they were. The one exception is a task branch that was behind `origin/<branch>` and then needs a rebase onto the default branch: it keeps the fast-forward.

A sync can also be blocked by other files that git could not bring back:

- **Files that git does not track**, ignored ones such as a local `.env` included, where the update or a rebased commit writes. A plain `git pull` would replace an ignored file there. The same goes for a checked-out submodule that the update turns into something else.
- **Files marked with `git update-index --assume-unchanged`**, edited or not, when the branch has to be rebased: git does not see their edits and would drop them. A fast-forward goes ahead unless it changes one that you edited. An edited file marked `--skip-worktree` blocks both only when they change it. Unmark them with `git update-index --no-assume-unchanged <file>`.
- **Files that git had written**, when a fast-forward or the start of a rebase stopped part-way, for example on a full disk or because of a lock. The result names them and says how to put them back.

Edits inside a submodule, and a submodule at another commit, stop nothing. A submodule commit that you staged is a change like any other.

To unblock a repository, commit, stash, discard or move the files, then sync again. The dashboard raises a `refresh.blocked` [notification](../../configuration/notifications/#categories) when a repository becomes blocked, and shows it as [blocked](../../api-reference/repositories/#blocked-repositories) until a sync succeeds, whether it is yours or a scheduled one.

> **Note:** Earlier versions stashed your changes during a sync. If one was killed before it gave them back, the next sync moves them to `git stash list`, fails with `not synced`, and names the stash. The one after that goes ahead. The changes can be from another worktree of the repository: `git stash list` shows the branch.

## Known problems

- **An edit made while a rebase runs can be lost.** If the rebase then conflicts, `git rebase --abort` puts the files back as they were committed. The window is the few moments of the rebase itself.
- **The clean-up of a merged branch deletes commits that you never pushed to it.** `git reflog` still has them.
- **An ignored file named like `x~HEAD` or `x~<commit> (<subject>)` can be lost** when a rebase meets a conflict between a file and a directory, since git writes its own copy there.
- **A file that you put in the place of a submodule's directory can be lost**, when the update puts a file, a link or a directory there. A plain `git merge` does the same.
- **A tracked file that you deleted, but did not stage as deleted, comes back** when a fast-forward changes it, as with a plain `git merge`.

## Dry run

`--dry-run` does not fetch, so it cannot predict what a fetch would change. It reports `would fast-forward <default>` for a repository on the default branch and `would rebase onto origin/<default> & push` for one on a task branch. It reports `would skip` for a rebase in progress or a task branch with no upstream. Below that it lists the files with uncommitted changes, and those marked assume-unchanged, with `would be blocked by` and when: only a fetch tells whether they are in the way. It does not look for untracked files.

{{< cli "sync-dry-run" >}}

## Worktree clean-up (prune)

With [`worktree_auto_prune`](../../configuration/worktrees-and-familiars/) on (off by default), each successfully synced repository then has its landed and orphaned worktrees removed, by the same rules as the [prune](../../plugins/familiars/#what-prune-keeps) on the dashboard.

{{< cli "sync-one" >}}

> **Warning:** A removed worktree takes its git-ignored files (build output, a local `.env`) with it.

If the live agent sessions, or the worktrees of another tracked repository, cannot all be read, nothing is removed. A repository whose sync failed or was blocked is not pruned, and that is reported. `--dry-run` removes nothing.

The dashboard server's scheduled auto-sync (`refresh_interval`) prunes the same way after it syncs, except for repositories in `auto_sync_excluded_repos`, and logs the same lines. A manual refresh, **Sync all** on the dashboard and `arc refresh` never remove worktrees.

## Results

| Line starts with | Meaning |
|------------------|---------|
| `✓` | Updated or pushed, or `up to date`. `--all` counts the latter as unchanged |
| `♻` | Merged branch removed |
| `⏭` | Skipped, with the reason |
| `✗` | Failed, with the reason |
| `✗ blocked:` | [Files in the working tree](#uncommitted-changes) stop the sync; they are listed below it. The dashboard shows the repository as [blocked](../../api-reference/repositories/#blocked-repositories) until a sync succeeds |
