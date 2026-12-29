---
date: '2026-12-28'
title: 'Keep Auto-Stashes Under Their Own Ref'
draft: false
icon: "inventory_2"
description: 'Put uncommitted changes aside only when a sync has to move the branch, under a ref of their own, and leave untracked files in place.'
weight: 20
tags: ["architecture", "git", "reliability"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-28 |

## Context and Problem Statement

A sync ran `git stash push -u` before it fetched and restored the entry at the end. Files disappeared from the working tree for as long as the network took, a restore that conflicted was reported as a successful sync, and the entry was in `refs/stash`, which all worktrees and the user share. Git takes an entry off that by its position, so an entry pushed at the wrong moment could be deleted in place of ours. How should a sync put uncommitted changes aside?

## Considered Options

1. **`git stash push -u` in `refs/stash`**, with a token in the message and a lock between `arc` processes
2. **`git stash create`, a ref of our own and a reset**
3. **`--autostash` of `git merge` and `git rebase`**

## Decision Outcome

Chosen option: **a ref of our own**, `refs/arcanum/autostash/<token>`. It is created and deleted by name, so nothing of the user's can be taken for it, and no lock is needed for that. `--autostash` covers one command, while a sync restores after a push that may fail, and git has no such option for a checkout.

- A sync fetches, and stashes only once it knows that `HEAD` has to move.
- Only tracked files are stashed. Untracked ones stay in place, and git refuses an update that would overwrite one.
- Ignored files stay in place too. Git overwrites one where an update writes a file, so the fast-forward and the checkout run with `--no-overwrite-ignore`. A rebase has no such option, so before each one, and before the fast-forward that replaces it when there is nothing to replay, the sync looks for a file that git does not track at a path that the new base adds, and at a path that a commit of `<base>..HEAD` writes (a deletion does not count), since a replay writes those even when neither end has them. It is skipped when there is one. Whether the file is ignored at that moment does not count: the stash puts back the committed rules, and the new base can bring others.
- Git lists nothing in a submodule as untracked, and a stash leaves it out. So moving a task branch is also skipped when the new base, or a commit of `<base>..HEAD`, puts something other than a submodule at, below or above a submodule whose directory is not empty. The fast-forward of the default branch and its checkout have no such check, and `--no-overwrite-ignore` does not cover it: git deletes a checked-out submodule that they turn into a file or a link, or whose parent directory they turn into one (#162).
- A rebase and the restore of a stash run with `merge.directoryRenames=false`, so that a new file is not carried to a path that was not looked at.
- Before the reset, the stash is compared with the working tree. The sync is skipped if a tracked file was edited since, if something untracked is in the place of a tracked file, which a reset would delete, or if a file marked assume-unchanged has other content than the index, which a stash leaves out and a reset overwrites. Aborting a rebase resets too, so the sync looks for such a file before each rebase, with or without something to stash.
- With no commits of `<base>..HEAD` to replay, the sync runs `git merge --ff-only` and not `git rebase`. A rebase can stop half-way even then, for example when the new base brings an `eol` attribute that makes a file look modified that git has just written, and its abort resets every tracked file. A fast-forward has nothing to abort, and git refuses it when it would change an edited file, also one marked assume-unchanged. `--no-autostash` and `--no-squash` go against the user's merge settings, since git's own auto-stash resets the files too.
- `HEAD` is put back with `git reset --keep`, which refuses to overwrite what was edited since. After a failed push it is put back only if it is still the rebased commit, so a commit made during the push stays on the branch.
- Output that the sync parses is read from git's standard output alone. A warning on standard error, about settings that cannot be read or a broken ref, is not part of the answer, and a line that is not a commit and a ref under `refs/arcanum/autostash/` is not a stash.
- A stash that cannot be restored in full is moved to `refs/stash`, where the user looks for it, as git does with its own auto-stash. The result is `unrestored`, whatever else the sync did, and the server raises a notification.
- A sync holds a shared advisory lock on the git directory while it has a stash. One that finds a stash and can take the lock alone knows that its owner was killed, moves the stash to `refs/stash` and reports it.

### Positive Consequences

- A sync with nothing to bring in does not touch the working tree.
- The user's stash, and a stash of another worktree, cannot be dropped by mistake.
- Changes that a killed sync left behind are found again.

### Negative Consequences

- An untracked or ignored file at a path that the update adds stops the sync until the user moves it. Before, the sync went on and the restore failed, or the ignored file was replaced.
- An edited assume-unchanged file stops every sync that has to stash or to replay commits, until the user unmarks or reverts it.
- A file that git does not track, at a path that a commit of the branch writes, stops every sync that rebases it, until the user moves the file or the commit leaves the branch.
- An update that replaces a checked-out submodule stops every sync that rebases it, until the user moves the directory away.
- After upstream renamed a directory, a new file of the user's stays in the old one.
- The stash is still held during the push of a rebased branch, since a failed push has to put the branch back.
- While a sync runs, or after it was killed and until the next one, its stash is not in `git stash list`.
- Where the file system has no advisory locks, a stash in use can be taken for one left behind. It is then restored and also kept in `refs/stash`.

## Links

- Refines [ADR 019](../019-bounded-subprocesses/)
