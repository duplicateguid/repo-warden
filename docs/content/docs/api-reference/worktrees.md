+++
title = "Worktrees"
description = "List, remove and clean up a repository's git worktrees."
icon = "account_tree"
draft = false
toc = true
weight = 304
tags = ["api", "worktrees"]
+++

## List Worktrees

```
GET /api/repos/:id/worktrees
```

The first entry is the main worktree.

```json
{ "worktrees": [{
  "path": "/home/user/Git/.worktrees/my-project-feature",
  "branch": "feature/x", "head": "a1b2c3d",
  "isMain": false, "isBare": false, "detached": false, "locked": false, "prunable": false, "merged": false,
  "status": "uncommitted", "uncommittedChanges": 3, "ahead": 2, "behind": 0, "hasUpstream": true,
  "lastCommitAt": "2026-01-10T09:00:00Z",
  "lastCommit": { "subject": "fix: retry a dropped request", "at": "2026-01-10T09:00:00Z" },
  "remoteGone": false,
  "state": "at-risk", "stateSince": "2026-01-10T09:00:00Z"
}] }
```

`hasUpstream` is omitted without an upstream, and `ahead` and `behind` are then zero. `lockReason`, `prunableReason`, `lastCommitAt` and `lastCommit` are omitted when unknown. `remoteGone` means the upstream branch was deleted. `fresh` marks a [new worktree with no commits](../../plugins/familiars/#new-worktrees-with-no-commits), which is `parked` although `merged` is true; it is omitted when false.

`state`, `stateSince`, `session`, `pr` and `nothingToLose` are described under [Familiars](../familiars/). A main worktree without a live session has no state.

## Remove Worktree

```
DELETE /api/repos/:id/worktrees
```

```json
{ "path": "/home/user/Git/.worktrees/my-project-feature", "force": false }
```

Runs `git worktree remove`; the branch is kept. **Files git ignores in the worktree are deleted too.** `path` must be as listed; `force` removes a dirty or locked worktree. To remove several, send one request each. The response is the refreshed list.

The removal [holds the worktree](../repositories/#one-change-at-a-time): it is refused while the worktree is being synced, and waits while another worktree of the repository is. The sessions are read after that wait.

| Status | Why |
|--------|-----|
| `400` | No `path`, or it is the main worktree |
| `404` | Not a worktree of this repository |
| `409` | A live agent session is in it, or the sessions cannot all be read. `force` does not override this |
| `409` | The worktree is being synced or changed: `already syncing` |
| `409` | An agent has a [rebase](../../cli-reference/sync/#assisted-rebase) there |
| `500` | git refused to remove it, or the request was closed while it waited |
| `503` | The daemon is stopping or restarting |

## Prune Worktrees

```
POST /api/repos/:id/worktrees/prune
```

Cleans up the worktrees that are **landed** (branch merged into the default branch, other than a [new worktree with no commits](../../plugins/familiars/#new-worktrees-with-no-commits)) or **orphaned** (directory gone, or branch deleted on the remote, **even if never merged**). Branches and commits are kept, ignored files are deleted, and `--force` is never used.

Optional body:

```json
{ "includeParked": true }
```

`includeParked` also removes parked worktrees with `nothingToLose`. The scheduled clean-up and `arc sync` never set it.

```json
{ "worktrees": [], "removed": ["/home/user/Git/my-project-landed"],
  "skipped": [{ "path": "/home/user/Git/my-project-feature", "reason": "a live agent session is in it" }] }
```

A worktree is skipped, with the reason, when a live session is in it (or a session's directory is unknown), it is locked, has uncommitted or untracked files or conflicts, contains another worktree or tracked repository, has a [rebase](../../cli-reference/sync/#assisted-rebase) that an agent has, is no longer recognised by git, is in another state, or git refuses. A Claude subagent worktree is also kept while any session is live in the repository. Each removal holds its worktree as [Remove Worktree](#remove-worktree) does: one that is being synced is skipped with `already syncing`, and the scheduled clean-up does the same. The worktrees and sessions are then read again, and a worktree that no longer qualifies is skipped.

`400` for an invalid body. `409` when the live sessions, or the worktrees of another tracked repository, cannot all be read: nothing is removed.
