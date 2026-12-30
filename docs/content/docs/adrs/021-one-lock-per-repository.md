---
date: '2026-12-28'
title: 'One Lock per Repository'
draft: false
icon: "lock"
description: 'Hold each checkout without queueing, and take the worktrees of one repository in turn, in one lock shared by everything in the process that changes a repository.'
weight: 21
tags: ["architecture", "git", "reliability"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-28 |

## Context and Problem Statement

Each bulk run made a lock of its own and the requests of the dashboard took none, so a sync could overlap another on the same checkout, one rebasing under the other. Worktrees of one repository share its refs: syncing several at once, as **Sync All** does with one request for each, made git fail their fetches because another had written the ref. What should keep these apart?

## Considered Options

1. **A blocking lock per repository**, keyed by git's common directory
2. **A lock per repository that refuses when it is taken**
3. **A checkout that refuses when it is taken, and worktrees of one repository that wait their turn**
4. **A lock in the file system**, which `arc` commands would respect too

## Decision Outcome

Chosen option: **refuse per checkout, wait per repository**, in `internal/repolock`. The server owns the one `Locks` of the daemon and gives it to the scheduler. Sync, pull, amend, branch refresh, worktree removal and prune hold the repository while they run. A rebase that waits for or is with an agent ([ADR 028](../028-assisted-rebase/)) holds no lock: it is taken to accept or roll back the result, and changes to that checkout are refused meanwhile. A removal, and each removal of a prune, holds the worktree it removes and takes the turn of its repository, so a worktree that is being synced is not removed. It holds no second checkout, since the two would wait for the same turn.

- A checkout that is being changed, or already waits its turn, is refused at once: a second sync of it would add nothing. A sync reports `skipped` with `already syncing`; a prune skips that worktree with the same reason; the other requests get `409`.
- Another worktree of the same repository waits, so that it is synced and not reported as busy. No more can wait than the repository has checkouts, and every git command has a [time limit](../019-bounded-subprocesses/). A request for one repository that is waiting gives up when its client leaves. A sync of all repositories does not. Both give up when the daemon [is stopping](../022-drain-before-stopping/); a change that has started does not end with the request.
- A blocking lock alone lets requests pile up behind a repository that is slow to answer. One that only refuses leaves all but one worktree out of a **Sync All**.

### Positive Consequences

- No sync, pull, amend or branch refresh of the daemon, and no worktree removal or prune asked for on the dashboard or run after a sync, runs while another works on the same checkout.
- Worktrees of one repository no longer fail each other's fetches.

### Negative Consequences

- A request for one worktree can take as long as the syncs of its siblings that go first.
- The lock is in memory. An `arc` command run beside the daemon is not held off by it.
- Code that changes a repository has to take the lock itself; nothing enforces it. Commands run from the dashboard, cantrips, the security fixer's worktree removal and prune (`internal/security`) and `DELETE /repos/{id}` do not.

## Links

- Refines [ADR 019](../019-bounded-subprocesses/)
