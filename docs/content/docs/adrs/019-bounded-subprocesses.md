---
date: '2026-12-28'
title: 'Bound Every Subprocess Through One Package'
draft: false
icon: "timer"
description: 'Start subprocesses through a shared package that ties them to a context, and give each kind of git command its own deadline.'
weight: 19
tags: ["architecture", "git", "reliability"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-28 |

## Context and Problem Statement

Git ran without a deadline, so one fetch from a remote that had stopped answering held the scheduler until the service was restarted. A context alone does not fix that: Go kills only the process it started, then keeps reading until every child that inherited the output has closed it. `internal/github` had a fix of its own for `gh`. How should every subprocess be bounded, and what may be interrupted?

## Considered Options

1. **A shared package that builds bounded commands**, with a test that fails code going around it
2. **The same few lines in each package** that starts a process
3. **One fixed timeout for every command**, applied by the shared package

## Decision Outcome

Chosen option: **a shared package**, `internal/boundedexec`, with `boundedexec/execguard` as the test. The bound is easy to leave out and nothing shows that it is missing until something hangs.

- The package ties a command to a context and closes its output shortly after the end of either. It sets no deadline, because only the caller knows what is slow and what is stuck.
- `internal/git` sets the deadline by the kind of command: 30 seconds for a local read, 5 minutes for a network call, 5 minutes for a local write.
- `kubectl` and `helm` share 30 seconds for each request. A command run from the dashboard has an hour, since it may be a build. Installing a plugin gives `gh` 30 seconds, a clone 5 minutes, a download 10 and a hook 20.
- `internal/github` sets no deadline either: a check of one branch and a search of an account need different ones. In the server a call of `gh` has 30 seconds. `arc pr` has 15 for each repository, since somebody is waiting for it, and it can also be interrupted: every command of `arc` runs under a context that Ctrl-C ends.
- `sudo`, which the updater uses under `/usr` and `arc daemon install` to replace a system-wide service, runs as root and `arc` may not be allowed to kill it. If it does not end in time it is left behind.
- `arc daemon` gives a `systemctl` command that waits for a unit, through `sudo` or not, and `loginctl`, 2 minutes, which is longer than the daemon may take to end. `is-active` has 10 seconds, and no answer counts as not active.
- A sweep of Zellij sessions gives each command 30 seconds and the whole no limit, so that a session which does not answer takes no time from the others. Only the last sweep, made as the daemon stops, has 10 seconds in all, which is less than the daemon waits. Since a sweep can take minutes, a running session is looked at again before it is removed, and an exited one is removed without `--force`.
- When the caller's context ends, reads and network calls are stopped. A local write that has started is left to finish, and nothing after it starts. What a sync still owes the repository, such as aborting a rebase, is done regardless.
- A pull is two commands: a fetch, which may be stopped, and a fast-forward, rebase or merge from what was fetched, which is a local write.
- What `git pull` did besides is done explicitly: a tracked remote that `fetch --all` passes over is fetched by name, and with `submodule.recurse` on the submodules follow. Commits that are already here are checked out as a local write; a further command that may be stopped fetches the rest. As in a pull, a submodule that the update adds is not cloned. No other command recurses into submodules, because git overwrites uncommitted edits there.
- Git runs in a session of its own, and all of it has ended before the caller goes on, so nothing left over writes to the repository during a repair. That takes the terminal away, so at a terminal the commands that may ask for a passphrase (network calls, commits, rebases and merges that make commits) share the caller's session instead. Ctrl-C reaches those directly and stops them.
- `internal/security` gives a build 20 minutes, a scan 5 and a fix's AI agent 15. Stopping one asks its process group to stop, then kills it, and a scan that was stopped has failed: what it had found is not shown as its result, though what it said is kept. The exception is a background scan stopped to make way for another or by the end of the service, which saves nothing ([ADR 027](../027-background-scans-yield/)). A build that was stopped, or that failed, leaves no SBOMs: the ones it had written are removed, because they may not be all of them.
- Claude Code starts the shell of each tool in a session of its own, outside that group. Only the agent can stop such a tool, so the agent has 10 seconds after it is asked to stop, where other commands have 2.
- `internal/rebaseassist` gives the agent of a stopped rebase 15 minutes. What that agent leaves in its group is stopped also when it exits by itself, so that nothing goes on in the working tree while the result is checked.
- In the server, a request that changes a repository goes on after its page is closed. A request that only reads ends with it.

### Positive Consequences

- A remote that does not answer costs one repository one sync, and stopping the scheduler stops a sync under way.
- An interrupted sync does not leave half a checkout behind. It undoes a rebase, or its result says that the rebase is still in progress.
- A command that was stopped is told apart from one that answered "no", so a timeout is never read as "this branch is gone".

### Negative Consequences

- Every function that runs git takes a context.
- A fetch, or a hook, that really needs more than 5 minutes is stopped each time. It has to be run in a terminal.
- Git cannot ask for a user name or a password: `GIT_TERMINAL_PROMPT=0` is always set, so an HTTPS remote needs a credential helper.
- A stop can take as long as the local write under way.
- A local write that reaches its own deadline is stopped part-way. The sync undoes a rebase after that, but a fast-forward can leave files that were already written. The sync then names them: see [ADR 026](../026-sync-stops-at-uncommitted-changes/).
- At a terminal, a rebase or commit that is stopped at its deadline can leave a hook running, since it has no session of its own.
- One command that takes too long fails the whole read of a repository, so a worktree on a disk that does not answer makes its repository `unreadable` instead of clean.
- The daemon waits for that before it exits, but not for ever: [ADR 022](../022-drain-before-stopping/) has the limits.
- A tool that Claude Code started, and did not stop when it was asked to, runs on after the fix was cancelled or reached its time limit. It can still write to the fix worktree.
- Not every subprocess goes through the package yet. Of the calls still to be moved, `git --exec-path`, `mkcert` and the Windows `certutil` have no deadline.
- A scan, or a fix that is not a [background job](../035-background-jobs-on-pueue/), has a session of its own too, so Ctrl-C on `arc daemon foreground` does not reach it. The daemon has to stop it, which it does when it [shuts down](../022-drain-before-stopping/).

## Links

- Refines [ADR 002](../002-git-cli-over-git-library/)
