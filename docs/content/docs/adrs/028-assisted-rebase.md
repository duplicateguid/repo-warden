---
date: '2026-12-30'
title: 'Assisted Rebase'
draft: false
icon: "merge"
description: 'Opt in to have an agent resolve a stopped rebase in place, and check the result before it is pushed.'
weight: 28
tags: ["architecture", "git", "ai", "reliability"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-30 |

## Context and Problem Statement

A sync that stops a rebase on a conflict aborts it, and the branch waits for the user ([ADR 026](../026-sync-stops-at-uncommitted-changes/)). The user can have the AI CLI that already fixes CVEs try such a conflict. Where should it work, and what of its work should be pushed?

## Considered Options

1. **Keep aborting**, and leave every conflict to the user
2. **Rebase in a temporary worktree**, and move the checkout once it is done
3. **Leave the rebase stopped in the checkout**, and have an agent resolve it there

## Decision Outcome

Chosen option: **resolve it in place**, only when `assisted_rebase` is on. A temporary worktree has the problems that [ADR 026](../026-sync-stops-at-uncommitted-changes/) names, and hooks and submodules see another directory there.

- **The daemon only.** `arc sync` ends when the command does, so it aborts as before.
- **The agent is not trusted with the result.** Arcanum pushes only a finished rebase of the same branch that leaves no conflicts or new conflict markers, sits on the intended commit and still has every commit that was to be replayed. Anything else is rolled back. The push uses the same lease as a sync, without waiting for a review.
- **The branch is not lost track of.** `refs/arcanum/pre-rebase/<branch>` is where it was, until the next successful sync deletes it or a later rebase writes over it, and `refs/arcanum/unchecked/<branch>` keeps a sync from pushing a result that nothing has accepted.
- **One agent at a time, with a deadline**, and the job saved on disk, so that a restart rolls back a rebase that was cut off.
- **A scheduled sync does not hand the same failed conflict over again**, on every run. A sync of the one repository that the user asks for tries again.
- **The stopped rebase holds no repository lock**, which would hold up other requests for that long. The lock is taken to accept or roll back, and the changes that the dashboard makes to that checkout are refused meanwhile.

### Positive Consequences

- A conflict can be resolved and pushed while nobody is at the machine.
- A result that fails the checks leaves the branch as an aborted rebase would.

### Negative Consequences

- The checks cannot tell whether a resolution is right. A wrong one that passes them is pushed.
- The agent runs with every tool approved in the user's checkout. That it does not push or touch other refs is only in its instructions.
- The working tree is in the middle of a rebase for as long as the job waits and runs. Work done there meanwhile can be lost on a roll back.
- A branch stacked on a squash-merged one is usually refused.

## Links

- Refines [ADR 026](../026-sync-stops-at-uncommitted-changes/) and [ADR 021](../021-one-lock-per-repository/)
- Builds on [ADR 019](../019-bounded-subprocesses/)
