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
| On a task branch with a remote branch | Fetch, rebase onto `origin/<branch>` if others pushed to it, rebase onto `origin/<default>`, push with `--force-with-lease=<branch>:<fetched sha>`. A branch with no commits of its own to replay is fast-forwarded instead of rebased |

The default branch is the one `origin/HEAD` points to, or `main` or `master` if that is not set.

A remote with `skipFetchAll` set is fetched by name when it is `origin` or the one the branch tracks. `arc pull` and `arc refresh` do the same for the tracked one.

A branch counts as merged when it was pushed before and its remote branch no longer exists after the fetch. A branch that was never pushed is left alone (`no upstream branch`). The clean-up deletes a merged branch even if it has commits that you never pushed: `git reflog` is then the way back to them. If the default branch then cannot be fast-forwarded, because it has commits of its own or an untracked file is in the way, it is left as it is and the result says so.

## Submodules

When git's [`submodule.recurse`](https://git-scm.com/docs/git-config#Documentation/git-config.txt-submodulerecurse) is on, submodules are checked out at the commits the updated branch records, as `git pull` does. This also holds for `arc pull` and for the checked-out branch in `arc refresh`.

- A submodule that you moved to another commit, staged or not, or never checked out, is left as it is. One that the update adds is not cloned: run `git submodule update --init` for that.
- Uncommitted edits in a submodule are kept. If they are in the way, or a commit cannot be fetched, the repository is updated but reported as failed, with the reason. Run `git submodule update --recursive` once that is solved: the next sync takes the submodule for one you moved. Until then every sync ends with `not at the recorded commit, left as is:` and its path.
- An update that turns a submodule into something else is not covered by the line above: see [before a rebase](#before-a-rebase) and [known problems](#known-problems).

With the setting off, which is git's default, submodules are not touched.

## Safety checks

- [Uncommitted changes](#uncommitted-changes) are stashed or left in place rather than overwritten.
- Repositories with a rebase, merge, cherry-pick or revert in progress are skipped, as are task branches with no upstream.
- Branches whose push target is not `origin/<branch>` (for example through `pushRemote` or `remote.pushDefault`) are skipped before anything changes.
- Commits that others pushed to your branch are rebased in first. On a conflict the repository is skipped as `diverged from origin/<branch>; resolve manually` and nothing is pushed. A remote tip that this clone pushed itself (for example after `arc amend --no-push`) counts as your own rewrite and is pushed over.
- A remote commit that looks like an older version of your own work (once in this clone's history, or with the same author and author date as a local commit) is never rebased onto; the repository is skipped with the same message.
- A local merge commit that carries its own changes (conflict resolution, `--no-commit` edits) is not rebased away; the repository is skipped.
- A rebase is not started while it [could lose something](#before-a-rebase) that is not committed; the repository is skipped.
- A conflicting rebase is aborted and the branch put back. A failed push also reverts to the pre-rebase state, unless you committed on the branch while it was pushed: the branch then stays rebased, with your commit on top, and the result says so.
- A sync that is interrupted, or that meets a [time limit](../../cli-reference/#time-limits-and-interrupts), aborts its rebase and restores your changes like any other failure. The next sync starts over. If they cannot be restored then, the result names the stash that holds them.
- Nothing is pushed if the branch already matches the remote.
- The daemon runs [one change at a time](../../api-reference/repositories/#one-change-at-a-time) on a repository. That does not reach this command, so a sync here can overlap one of the daemon's.
- If a push times out after the remote accepted it, the next sync reports the branch as diverged. Once you have confirmed the remote tip is yours, reset the local branch to `origin/<branch>`.

## Uncommitted changes

A sync fetches first. Only when the branch has to move, by a fast-forward, a rebase or a checkout, are your changes to tracked files stashed, and they are restored at the end, staged again where they were staged. If there is nothing to bring in, or only something to push, your files are not touched.

Untracked files are not stashed, and nor are files that git ignores, such as a local `.env`: they stay where they are, except in the cases under [known problems](#known-problems) that lose work. When the update adds a file at a path where you already have one, the sync reports the file instead of updating the branch: move it away and sync again. A plain `git pull` would replace an ignored file there. The same goes for an untracked file in the place of a tracked one, for example after `git rm --cached`.

A stash leaves out edits to a file that you marked with `git update-index --assume-unchanged`. A sync that would have to stash is skipped while such a file has edits, and names it: unmark it with `git update-index --no-assume-unchanged <file>`.

Edits inside submodules are not stashed either. A submodule commit that you staged in the repository comes back staged, and the submodule stays at it.

If your changes conflict with what the sync brought in, its result starts with `⚠` and names a stash, and the dashboard raises a `refresh.unrestored` [notification](../../configuration/notifications/#categories). The update itself is done. Then:

1. Resolve the conflict markers in the files it names. If it says that git refused to restore, run the `git stash apply` command it gives, once nothing is in the way.
2. Delete the stash with `git stash drop` when you no longer need it. It holds all of your changes as they were before the sync.

The same result, starting with `not synced`, appears when an earlier sync was killed before it could restore your changes. That sync only moves the changes to your stash; the next one goes ahead. They can be from another worktree of the repository: `git stash list` shows the branch.

While a sync runs, its stash is under `refs/arcanum/autostash/`, not in `git stash list`, so your own stashes and those of other worktrees are never touched.

### Before a rebase

A rebase writes over ignored files without asking, and aborting one puts every tracked file back to what is committed. So before it rebases or fast-forwards a task branch, each time, a sync is skipped, naming the file, when:

- a file marked assume-unchanged has edits, even if it is your only change, and there are commits of your branch to replay;
- a file that git does not track, ignored or not, is where the new base adds a file or a submodule;
- a file that git does not track, ignored or not, is at a path that one of the commits to be replayed writes. A commit that only deletes the path does not count. This also holds when a later commit of the branch removes the file again, for example after committing a `.env` by mistake and then `git rm --cached`;
- the new base, or one of those commits, puts a file, a symbolic link or a plain directory where you have a checked-out submodule, or above it. The result says `<path> is a submodule here`, whether or not the submodule has changes.

If the file is in a git repository of its own inside this one, the result names the directory of that repository.

With no commits to replay the sync does not rebase: it fast-forwards the branch, also when a file has such an edit. A fast-forward has no abort that resets your files, and git refuses it if the update changes the edited file, so your edit stays. The result then says `diverged from origin/<branch>` if the update came from the remote branch, although your branch is only behind, or `rebase conflicts`, with the file git names, if it came from the default branch. A sync that also has other changes to stash is still skipped, as described [above](#uncommitted-changes).

Move the file away, or unmark it, and sync again. A file that you move back while those commits are still on the branch stops the next rebase again.

Neither the rebase nor the restore of your changes follows a directory rename, whatever `merge.directoryRenames` says. A new file of yours in a directory that was renamed upstream stays in the old directory, where you put it: move it yourself.

## Known problems

These can lose uncommitted work:

- On the default branch, and in the clean-up of a merged branch, an update that turns a checked-out submodule, or a directory above it, into a file or a symbolic link deletes the submodule's directory, with its uncommitted work and, if the submodule has a `.git` directory of its own, its history. Commit and push what is in the submodule before you sync.
- When a rebase conflicts, the abort can write a tracked directory that holds a file marked assume-unchanged back over an ignored file that replaced it.
- When a rebase conflicts between a file and a directory at `x`, git writes its own `x~HEAD`, over an ignored file of that name.

These leave your files alone but stop the sync:

- On a task branch that has to be rebased, a staged submodule commit that is your only change makes the sync fail with `rebase conflicts`. Commit or unstage it.
- After a merged pull request that stopped tracking a file (`git rm --cached`), the clean-up can fail at the checkout on every sync, because your local default branch still tracks the file. Run `git fetch origin <default>:<default>`, then sync again.

## Dry run

`--dry-run` does not fetch, so it cannot predict what a fetch would change. It reports `would fast-forward <default>` for a repository on the default branch and `would rebase onto origin/<default> & push` for one on a task branch. It reports `would skip` for a rebase in progress or a task branch with no upstream. Repositories with uncommitted changes are marked `(auto-stash if needed)`, since only a fetch tells whether the branch has to move.

{{< cli "sync-dry-run" >}}

## Worktree clean-up (prune)

With [`worktree_auto_prune`](../../configuration/worktrees-and-familiars/) on (off by default), each successfully synced repository then has its landed and orphaned worktrees removed, by the same rules as the [prune](../../plugins/familiars/#what-prune-keeps) on the dashboard.

{{< cli "sync-one" >}}

> **Warning:** A removed worktree takes its git-ignored files (build output, a local `.env`) with it.

If the live agent sessions, or the worktrees of another tracked repository, cannot all be read, nothing is removed. A repository whose sync failed, or left changes in a stash, is not pruned, and that is reported. `--dry-run` removes nothing.

The dashboard server's scheduled auto-sync (`refresh_interval`) prunes the same way after it syncs, except for repositories in `auto_sync_excluded_repos`, and logs the same lines. A manual refresh, **Sync all** on the dashboard and `arc refresh` never remove worktrees.

## Results

| Line starts with | Meaning |
|------------------|---------|
| `✓` | Updated or pushed, or `up to date`. `--all` counts the latter as unchanged |
| `♻` | Merged branch removed |
| `⏭` | Skipped, with the reason |
| `⚠` | Your [uncommitted changes](#uncommitted-changes) are in a stash, not all in your files. What else the sync did comes first |
| `✗` | Failed and restored, with the reason |
