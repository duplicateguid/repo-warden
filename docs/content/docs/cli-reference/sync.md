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
| On a task branch whose remote branch was deleted (merged) | Check out the default branch, delete the local branch, `merge --ff-only`; a branch that may have [unpushed commits](#merged-branches) is kept |
| On a task branch with a remote branch | Fetch, rebase onto `origin/<branch>` if others pushed to it, rebase onto `origin/<default>`, or fast-forward when there is no commit of yours to replay, push with `--force-with-lease=<branch>:<fetched sha>` |

The default branch is the one `origin/HEAD` points to, or `main` or `master` if that is not set.

A remote with `skipFetchAll` set is fetched by name when it is `origin` or the one the branch tracks. `arc pull` and `arc refresh` do the same for the tracked one.

A branch counts as merged when it was pushed before and its remote branch no longer exists after the fetch. A branch that was never pushed is left alone (`no upstream branch`).

## Merged branches

The clean-up does not delete commits that you never pushed. It reads `origin/<branch>` before the fetch removes it, and keeps a merged branch checked out, with the result `skipped`, when:

- The branch has commits that are neither in what `origin/<branch>` was nor in the default branch on `origin`. The result says how many.
- `origin/<branch>` was gone before the sync, so there is nothing to compare with, even if nothing is unpushed. Your own `git fetch --prune` does that, as do [`arc pull`](../pull/), [`arc refresh`](../refresh/), **Pull** on the dashboard, and a sync made while another branch, or another worktree of the repository, was checked out.
- The commits could not be counted.

Committing on a merged branch therefore keeps it, also after a sync was blocked by [uncommitted changes](#uncommitted-changes) there. A kept branch counts as skipped, not as a success: a repository that was shown as blocked stays so until a later sync succeeds. To finish, check that nothing is missing, then check out the default branch and delete the branch with `git branch -D <branch>`. To keep working on it, push it again with `git push -u origin <branch>`.

A sync that sees `origin/<branch>` removed notes where it was under `refs/arcanum/pruned/<branch>`, so that a clean-up that stopped can be finished by a later one.

If the default branch and the one on `origin` both have commits of their own, the clean-up leaves it as it is, the result says so, and a scheduled sync raises a `refresh.diverged` [notification](../../configuration/notifications/#categories).

## Submodules

When git's [`submodule.recurse`](https://git-scm.com/docs/git-config#Documentation/git-config.txt-submodulerecurse) is on, submodules are checked out at the commits the updated branch records, as `git pull` does. This also holds for `arc pull` and for the checked-out branch in `arc refresh`.

- A submodule that you moved to another commit, staged or not, or never checked out, is left as it is. One that the update adds is not cloned: run `git submodule update --init` for that.
- Uncommitted edits in a submodule are kept. If they are in the way, or a commit cannot be fetched, the repository is updated but reported as failed, with the reason. Run `git submodule update --recursive` once that is solved: the next sync takes the submodule for one you moved. Until then every sync ends with `not at the recorded commit, left as is:` and its path.

With the setting off, which is git's default, submodules are not touched.

## Safety checks

- [Uncommitted changes](#uncommitted-changes) are never stashed, moved or overwritten, with the [known exceptions](#known-problems). When they are in the way, the repository is blocked.
- Repositories with a rebase, merge, cherry-pick or revert in progress are skipped, as are task branches with no upstream.
- Branches whose push target is not `origin/<branch>` (for example through `pushRemote` or `remote.pushDefault`) are skipped before anything changes.
- Commits that others pushed to your branch are rebased in first. On a conflict the repository is skipped as `diverged from origin/<branch>; resolve manually` and nothing is pushed, unless the daemon hands the conflict to an [agent](#assisted-rebase). A remote tip that this clone pushed itself (for example after `arc amend --no-push`) counts as your own rewrite and is pushed over.
- A remote commit that looks like an older version of your own work (once in this clone's history, or with the same author and author date as a local commit) is never rebased onto; the repository is skipped with the same message.
- A local merge commit that carries its own changes (conflict resolution, `--no-commit` edits) is not rebased away; the repository is skipped.
- A conflicting rebase is aborted and the branch put back, except with the [assisted rebase](#assisted-rebase) on. If git cannot abort it, for example because of a lock that another process left, the result says so and names the command that gets you back to the branch. A fast-forward to `origin/<branch>` that came before the rebase is kept. A failed push also reverts to the pre-rebase state, unless while the branch was pushed you committed, staged something, edited a file that the revert has to write, or wrote a new one that git does not track there (an ignored one included): the branch then stays rebased, and the result says so.
- A rebase moves only the checked-out branch: `rebase.updateRefs` is not followed, so other local branches that point at a rebased commit stay where they are.
- Every rebase uses git's `ort` strategy, whatever `pull.twohead` says: with `pull.twohead=ours`, git would drop your commits as already upstream. It also ignores a submodule's `ignore` setting, with which git can drop a commit that only moves a submodule.
- A sync that is interrupted, or that meets a [time limit](../../cli-reference/#time-limits-and-interrupts), aborts its rebase like any other failure. The next sync starts over.
- Nothing is pushed if the branch already matches the remote.
- A branch that holds the result of an [assisted rebase](#assisted-rebase) that was not accepted is skipped.
- The daemon runs [one change at a time](../../api-reference/repositories/#one-change-at-a-time) on a repository. That does not reach this command, so a sync here can overlap one of the daemon's.
- A push that is still running when the daemon's wait for it [at a stop](../daemon/#arc-daemon-start-stop-restart) ends, when it meets the [time limit](../../cli-reference/#time-limits-and-interrupts) or when the command is interrupted is cancelled, and counts as failed. This holds for every push of a sync. If `origin` had already taken it, no commit is lost, but a branch that the sync had rebased is put back as described above, and the next sync reports it as diverged. Once you have confirmed that the remote tip is yours, run `git reset --keep origin/<branch>`.

## Uncommitted changes

A sync does not put your changes aside. It does what git can do with them in place, and otherwise stops, names the files and leaves them to you. "Changes" are those to tracked files, staged or not.

| Checked-out branch | With uncommitted changes |
|--------------------|--------------------------|
| Nothing to bring in | `up to date`. Merges of the default branch into yours stay as they are, where a sync without changes would flatten them |
| Only commits to push | Pushed |
| Can be fast-forwarded | Fast-forwarded, or blocked if the update changes the same files |
| Has commits that must be rebased | Blocked |
| Merged, its remote branch deleted | Blocked, since the changes belong to that branch. A branch that is [kept](#merged-branches) is `skipped` instead |

A blocked sync pushes nothing, and leaves your files, the index and the branch as they were. The one exception is a task branch that was behind `origin/<branch>` and then needs a rebase onto the default branch: it keeps the fast-forward.

A sync can also be blocked by other files that git could not bring back:

- **Files that git does not track**, ignored ones such as a local `.env` included, where the update or a rebased commit writes. A plain `git pull` would replace an ignored file there. The same goes for a checked-out submodule that the update turns into something else.
- **A file that git does not track, ignored or not, named `<path>~HEAD`**, where `<path>` is a file that the update adds or one of the branch's commits writes, or a directory above one. On a conflict between a file and a directory, git writes its own copy under that name, over an ignored file too, and the abort then deletes it. An ignored file or not, it blocks the rebase whether or not that would conflict.
- **Files marked with `git update-index --assume-unchanged`**, edited or not, when the branch has to be rebased: git does not see their edits and would drop them. A fast-forward goes ahead unless it changes one that you edited. An edited file marked `--skip-worktree` blocks both only when they change it. Unmark them with `git update-index --no-assume-unchanged <file>`.
- **Files that git had written**, when a fast-forward or the start of a rebase stopped part-way, for example on a full disk or because of a lock. The result names them and says how to put them back.

Edits inside a submodule, and a submodule at another commit, stop nothing. A submodule commit that you staged is a change like any other.

To unblock a repository, commit, stash, discard or move the files, then sync again. The dashboard raises a `refresh.blocked` [notification](../../configuration/notifications/#categories) when a repository becomes blocked, and shows it as [blocked](../../api-reference/repositories/#blocked-repositories) until a sync succeeds, whether it is yours or a scheduled one.

> **Note:** Earlier versions stashed your changes during a sync. If one was killed before it gave them back, the next sync moves them to `git stash list`, fails with `not synced`, and names the stash. The one after that goes ahead. The changes can be from another worktree of the repository: `git stash list` shows the branch.

## Assisted rebase

With [`assisted_rebase`](../../configuration/repositories-and-sync/#assisted_rebase) on (off by default), a sync of the daemon that stops a rebase on a conflict does not abort it. It leaves the rebase stopped in your working tree and hands it to the [agent CLI](../../configuration/ai-cli/#what-the-assisted-rebase-runs), which works there in the background. This covers both rebases of a task branch, onto `origin/<branch>` and onto the default branch, and only one that stopped with files in conflict: a sync that is blocked, or whose rebase did not start, is not handed over. Scheduled syncs, **Sync All** and the sync of one repository on the dashboard all do this. `arc sync` never does: it always aborts.

The sync itself ends at once, as `skipped` with `rebase conflicts: handed to an agent`. One agent runs at a time, so a repository can wait, with its rebase stopped, until the agents of others are done. Each has 15 minutes. Other syncs of the repository are skipped meanwhile, as for any rebase in progress.

### What is pushed

Arcanum pushes the result, with the same lease as any sync, only if the job ended without an error and all of this holds. A job ends so when the agent exited without an error, and also without any agent run, when no rebase was under way any more as its turn came: a rebase that you finish by hand while it waits is checked and pushed in the same way.

- The rebase has ended, no merge, cherry-pick or revert is in progress, and the same branch is checked out.
- No file is in conflict, and no file that the new commits change has more conflict markers than it had on either side.
- The new tip is not the old one, descends from the commit that was rebased onto, and no longer has the old commits.
- Every commit that the rebase was to replay is still there. A commit that git drops, or that the resolution leaves empty, gets the result refused; a branch stacked on one that was squash-merged usually ends so. A commit that git left out from the start, because the same patch is in the base, does not count. After a rebase onto `origin/<branch>`, a sync's usual check that no commit of the branch is gone applies too.

Otherwise, and when the agent fails, takes too long or is cancelled, the rebase is rolled back: aborted, or its result taken back, and the branch returned to where it was, keeping a fast-forward that came before. A push that fails puts the branch back in the same way. A result of a rebase onto `origin/<branch>` is pushed as it is; a later sync goes on to the default branch.

A branch that you pushed yourself in the meantime is not moved back. When a roll back cannot be done without taking something of yours, such as after a commit that you made once the rebase had ended, or when another rebase is under way, nothing is changed and a notification says so.

### Going back after a push

Before each rebase that it starts with the setting on, Arcanum notes where a roll back would return the branch to under `refs/arcanum/pre-rebase/<branch>`. The ref does not last: the next successful sync of the branch deletes it, with the default interval within about half an hour, and a later sync that starts a rebase writes over it. To go back, first [freeze](../../configuration/repositories-and-sync/#auto_sync_excluded_repos) the repository, do not sync it, and keep the commit under a branch of your own:

```bash
git branch before-rebase refs/arcanum/pre-rebase/<branch>
```

If the ref is gone or has moved on, `git reflog <branch>` shows where the branch was.

**That commit can lack commits that others pushed to your branch, and going back would then remove them from `origin`.** The `refresh.rebase.resolved` notification says which rebase was pushed:

- `rebased onto origin/<branch>`: the commit does not have the commits of the others that the rebase went to.
- `rebased onto origin/<default>`: the same is true if the sync first rebased your branch onto `origin/<branch>`, which the notification does not say.

So in both cases, check out the branch, fetch, note where `origin/<branch>` is now, and list what it has that neither `before-rebase` nor the default branch has:

```bash
git fetch origin
seen=$(git rev-parse origin/<branch>)
git log --format='%h %an %ad %s' before-rebase..$seen ^origin/<default>
```

After a sync the list normally has rewritten copies of your own commits: the same author, date and subject as in `git log before-rebase`, under another hash. A commit that is not a copy of one that `before-rebase` has is one that going back would remove, such as a commit that someone else pushed, before the sync or after it. In the same shell, run:

```bash
git reset --keep before-rebase
git push --force-with-lease=<branch>:$seen origin <branch>
```

If every commit listed was such a copy, run both. If not, run the reset, bring the other commits back with `git cherry-pick <commit>...`, oldest first, and only then push. The push names the commit that you compared with, so it is refused if anything was pushed since your fetch: fetch and list again then.

Until the push has succeeded, do not sync the repository. A sync, `arc sync` and one of a frozen repository included, takes the pushed result for your own rewrite and pushes over it.

### A result that nothing accepted

While the rebase is with an agent, `refs/arcanum/unchecked/<branch>` names the commit that it goes to. If the rebase has ended and the branch holds a result that was neither accepted nor rolled back, every sync, `arc sync` included, skips the branch and says so. To keep what is there, push it; to undo it, run `git reset --keep refs/arcanum/pre-rebase/<branch>`.

### Trying again

After an agent did not resolve a conflict, its result was refused or could not be pushed, or you cancelled it, the same conflict is not handed over again: the sync aborts the rebase as usual and ends with `not handed to an agent, since an agent did not resolve this conflict before`. That holds until the branch, what it is rebased onto or its remote branch changes, also across restarts. A sync of that one repository from its card or detail page tries again, as does [`retryRebase`](../../api-reference/repositories/#assisted-rebase) in the API. **Sync All** does not.

### While an agent has a rebase

- The dashboard refuses to amend, pull, refresh the branches of, or delete the repository, or to remove the worktree, and a clean-up of worktrees keeps it. Commands run from the dashboard, terminals, cantrips and `arc` commands are not stopped.
- Stopping or restarting the daemon stops the agent and rolls the rebase back, or pushes it if the agent had already ended. What cannot be settled then is rolled back at the next start.
- You and the agent share the working tree. Do not edit there while the card shows the agent.

## Known problems

- **Work done while a rebase is stopped for an agent can be lost on a roll back.** Edits of tracked files are lost with the abort, a merge, cherry-pick or revert that you started is aborted with it, and commits that you made while it was stopped are discarded with the result.
- **A rebase that you redo yourself can be rolled back.** If you abort the rebase that an agent has and run the same one again, without adding a commit, your resolution is taken for the agent's and can be rolled back. The result names the discarded commit; `git reset --keep <commit>` gets it back.
- **The agent is only told not to push.** It runs with every tool approved, so nothing but its instructions keeps it from pushing or from changing other refs.
- **An edit made while a rebase runs can be lost.** If the rebase then conflicts, `git rebase --abort` puts the files back as they were committed. The window is the few moments of the rebase itself.
- **An ignored file named like `x~<commit> (<subject>)` can be lost** when a rebase meets a conflict between a file and a directory, since git writes its own copy of a replayed commit's file there. That name cannot be told before the rebase, so nothing blocks it.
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
