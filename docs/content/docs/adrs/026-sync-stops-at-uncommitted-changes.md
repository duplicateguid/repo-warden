---
date: '2026-12-29'
title: 'A Sync Stops at Uncommitted Changes'
draft: false
icon: "front_hand"
description: 'Never put uncommitted changes aside. Do what git can do with them in place, and otherwise stop and name the files.'
weight: 26
tags: ["architecture", "git", "reliability"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-29 |

## Context and Problem Statement

A sync stashed uncommitted changes when it had to move the branch, and restored them at the end ([ADR 020](../020-auto-stash-under-its-own-ref/)). Each case that a stash does not cover needed a check of its own: ignored files, files marked assume-unchanged, submodules, a killed process, an update that conflicts with the changes. Those checks were the largest part of the sync, and new cases that lost work kept turning up. When the restore failed, the user had to sort out a stash that they had not made. What should a sync do with uncommitted changes?

## Considered Options

1. **Keep the auto-stash**, and add a check for each case that is found
2. **Do the work in a temporary worktree**, and move the checkout once it is done
3. **Stop, and name the files**

## Decision Outcome

Chosen option: **stop, and name the files**. The user knows what the changes are for and can commit, stash or discard them in a moment. A sync cannot, and has to be right about every way git can lose a file.

- The auto-stash has more states than can be tested. It takes the changes out of the working tree, so every failure after that is one that can lose them.
- A temporary worktree avoids the conflict in the rebase, but not at its end: the checkout still has to move to the result with the changes in it. It also writes all files twice, and hooks, filters and submodules see another directory.

"Uncommitted" means changes to tracked files, staged or not. Untracked files count only where the update writes.

- **A sync does all that git does with the changes in place**: a fast-forward, which git does in full or refuses, and a push. That covers most syncs of a repository somebody works in, so stopping at every change would be too strict.
- **It is `blocked` before a rebase and before the clean-up of a merged branch.** A rebase resets the working tree, and an abort does so again. Changes on a merged branch belong to that branch.
- **A merged branch is deleted only when nothing on it would be lost.** What `origin` had of it is read before the fetch prunes that, and kept under `refs/arcanum/pruned/<branch>` until the branch is deleted or is on `origin` again, so that a clean-up that stops can be finished later. A branch with commits beyond it that the default branch on `origin` lacks stays checked out, and the sync is `skipped`.
- **The reason is read from the files, not from git's message**, which is for people and can be translated. After a refusal, the paths that the update writes are compared with the files that git would not get back. What git itself wrote before it failed is told from an edit by its content, and is not put down to the user.
- **What git overwrites without asking is looked for first**: ignored files before a rebase, at every path that the new base adds or a replayed commit writes; a submodule that becomes a file; a file marked assume-unchanged, with which no rebase runs, edited or not.
- **Settings that change what a command does are turned off for it**: `rebase.autoStash`, `merge.directoryRenames`, `submodule.recurse`, and merge strategies such as `-s ours`, with which `--ff-only` drops the update.
- **A fast-forward that went ahead of a block is kept.** It loses nothing, and it is the state from which the next sync goes on.
- **`HEAD` goes back only with `git reset --keep`**, which refuses to overwrite an edit, and not at all while something is staged, since that command forgets what was, or while a file that git does not track, ignored ones included, is where it writes, since the command replaces an ignored one. There is no hard reset. A rebase that cannot be aborted is left as git leaves it, and the result names the command that gets the user out.
- Output that the sync parses is read from git's standard output alone.
- The blocked state is kept on disk and shown until a sync succeeds, by whichever process. A notification is raised when it begins.

A stash that an older version left under `refs/arcanum/autostash/` is still moved to `git stash list` and reported once. That code is in one file, `internal/git/stash_recovery.go`, and can be deleted when nobody updates from such a version any more.

### Positive Consequences

- Uncommitted changes stay in the files where the user put them, whatever happens to the sync or its process.
- There is no stash to find, and no merge of the changes that the user did not ask for.
- The code that moves `HEAD` can be read in one go.

### Negative Consequences

- A task branch with commits of its own is not updated while it has uncommitted changes. The repository falls behind until the user acts, so the dashboard has to make that plain.
- A file marked assume-unchanged stops every rebase, also when it has no edits.
- An edit made while a rebase runs is lost if the rebase conflicts, since `git rebase --abort` resets the files. The check runs right before the rebase, which leaves the moments of the rebase itself.
- A merged branch whose remote-tracking ref was pruned before the sync, by `git fetch --prune`, `arc pull` or `arc refresh`, is kept, since the sync cannot tell what was pushed. The user deletes it.

## Links

- Supersedes [ADR 020](../020-auto-stash-under-its-own-ref/)
- Refines [ADR 019](../019-bounded-subprocesses/)
- [ADR 028](../028-assisted-rebase/) leaves a conflicting rebase stopped instead of aborting it, where `assisted_rebase` is on
