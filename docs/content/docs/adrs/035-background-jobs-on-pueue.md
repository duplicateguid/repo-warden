---
date: '2026-12-31'
title: 'Background Jobs on pueue'
draft: false
icon: "pending_actions"
description: 'Long actions run as jobs, each in a process of its own that Arcanum''s own pueue supervises and a daemon restart leaves alone. A file per job is the truth about it.'
weight: 35
tags: ["architecture", "daemon", "reliability", "security"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-31 |

## Context and Problem Statement

A long action started from the dashboard ran under the request or under the daemon. A page reload ended a command, and a daemon restart or a self-update ended commands, cantrips and CVE fixes, with their output. What should run such work, so that it survives both and a page loaded later can show it?

Surviving a reboot is not part of the question.

## Considered Options

1. **A supervisor of Arcanum's own** in `arc`
2. **pueue**, an instance of Arcanum's own
3. **pueue**, sharing the queue the user may have
4. **Transient systemd user units**, one for each job
5. **Terminal multiplexer sessions**, such as Zellij's
6. **A message or workflow server**, such as NATS, Temporal or Restate

## Decision Outcome

Chosen option: **Arcanum's own pueue instance**, as the only backend. It runs on Linux, macOS and Windows, and has queues with parallel limits, output logs and process supervision. A supervisor of Arcanum's own would have to grow each of these. The other queue options are bound to one platform, need a server, or keep no record of how a task ended. Several backends were not wanted. Without pueue, or with an unsupported version, everything that runs without it goes on as before. So it does when the user switches jobs off, with `jobs.enabled`: no job is made then, and those that there are go on.

### How it works

- **A file for each job is the truth**, in the configuration directory, readable by the user only, and replaced whole. pueue supervises the process and holds the output.
- **A task is always `arc job run <id>`.** That process reads the file, does all the work and records how it goes. Nothing that a job needs runs inside the daemon.
- **The daemon is a starter and a viewer.** It writes the file, adds the task, lists jobs, relays the log from a byte offset and cancels. While a job is unfinished it compares the files with pueue's tasks.
- **The daemon says once when a job has ended**, also for one that ended while it was down. Running work as jobs is to make no more noise, so a cancel raises nothing, for any kind. A command job is reported as a command that runs under its request is: `command.complete`, and only if it ran for 30 seconds or more. A cantrip job raises `job.ended`, in a category of its own, if it failed, was interrupted or ran for 30 seconds or more. A fix raises the security events that one in the daemon does. Every other kind raises `job.ended` however it ended.
- **The daemon writes the command history, once for each command.** The job's process does not, since the history has no lock that other processes see. The entry has the job's id, and one that is there is not added again. After it is written the job's file says so, and until then each daemon tries again, so neither a page that left nor a restart loses or doubles it.
- **Only a repository of the configuration, or none, can be that of a job.** A command for any other path runs under its request, as every command does without pueue.
- **`pueued` is started as a transient systemd user service**, outside the daemon's unit, whose `KillMode=mixed` would otherwise kill it ([ADR 022](../022-drain-before-stopping/)). Without systemd it starts in a session of its own.
- Commands and cantrips run in one group and agent jobs in another, so a command never waits behind an agent.
- A cantrip is one job for each repository it runs in. The job holds the cantrip's name, and the command is read from the configuration when it runs. A detached cantrip and a directory that Arcanum does not manage make no job, and `arc cantrip run` makes none of its own. The Fleet Operations pane runs exactly that command, which is a `command` job like any other there.

- **A fix of CVEs runs whole in its job**: the worktree, the agent, the push, the scan and the pull request. The state that the Security tab reads stays the record of the fix, written by the job's process and naming the job. The daemon writes it only for a job that ended without saying how, and never marks a fix failed at its start while its job is known. Git, `gh` and the agent run in a login shell, which has what J-1 leaves out. Without pueue the daemon runs the fix, as before.

### Job rules

| Rule | What it says |
|------|--------------|
| J-1 A small environment | A task is added with an allow-list of names and paths, never a token or a key: pueue stores the environment of whoever adds a task in plain text. pueue's status, which has it, never reaches the browser or a log |
| J-2 No request text in a command line | The command is `arc job run <id>` with an id that Arcanum made. What to run is in the job's file |
| J-3 The checks move with the work | The command allow-list ([ADR 007](../007-pty-terminal-and-command-allowlist/)), the limits and the repository checks apply when a job is made and again when it runs |
| J-4 An instance of Arcanum's own | Its own configuration, socket and state. The user's queue is never read, paused or cleared |
| J-5 Ids are opaque | Jobs have random ids, and output is served by id only |
| J-6 A job that vanished is interrupted | It is not called failed, and what is left of its process groups is stopped. After a restart of `pueued` the waiting groups are started again |
| J-7 A pinned version range | `>=4.0.0, <4.1.0`, checked at the start and before each add |
| J-8 Agent jobs are careful | Always a new worktree, never the default branch, a draft pull request, started by hand. The permission flags of the CVE fixer are not widened |
| J-9 No lock across a stop | A job holds no repository lock while the daemon is away. The [assisted rebase](../028-assisted-rebase/), which works in the user's checkout, stays outside the runtime |

Each rule has tests that are named for it, `TestJ1_` to `TestJ9_`, in `internal/jobs`, `internal/jobs/pueue` and `internal/server`.

J-8 binds jobs in which an agent works by itself, of which the fix of CVEs is the first. A `session` job is not an agent job in this sense: the user drives it, in the checkout, under the rules of [ADR 007](../007-pty-terminal-and-command-allowlist/#decision-outcome). [ADR 036](../036-agent-sessions-hosted-in-jobs/) says how it runs.

### Why a cancel has two steps

A plain `pueue kill` sends SIGKILL, so the process that runs the job could record nothing, and programs that it started in process groups of their own would live on. So a cancel first records the request in the job's file and sends SIGTERM. The process has 10 seconds to stop its programs, record the end and exit; after that it is killed, and the daemon stops what is left. A job that waits is recorded as cancelled before its task is removed, and a process that starts meanwhile finds it cancelled. The file, not pueue's result, decides the outcome. A job that did not succeed with a cancel on record is `cancelled`, and without one a stopped job is `interrupted`. A logout or reboot can show as `failed` when the program exits on its own first.

pueue gives the number of a removed task out again, so each kill or remove first finds the task by its label, the job's id.

### What is kept and what is removed

The task of a finished job stays, since its log goes with it; so does that of an interrupted one. A task is removed only when its job was deleted or pruned, or when it still waits although its job has ended. `pueue clean` is never used, because it deletes the log of every finished job.

### Limits

| Limit | Value |
|-------|-------|
| Commands and cantrips at once | 10 |
| Commands, and cantrips, for one repository | 3 of each, waiting or running |
| Agent sessions | 1 for each repository and 4 in all. One more is refused |
| Fixes | 1 for each repository and 4 in all, waiting or running. One more is refused |
| Time a command or a cantrip may run | 1 hour |
| Finished jobs kept | 14 days, and no more than 200 |
| Size of a job's log | none |

### Positive Consequences

- A reload, a closed tab, a daemon restart and a self-update leave jobs running, and their output readable.
- A daemon that starts takes up the jobs that an earlier one started.

### Negative Consequences

- pueue is one more thing to install, and it is not in every distribution's packages. Its author does not design it for scripting, so its JSON can change: hence the version range.
- A log grows without limit until its job is pruned or deleted.
- Jobs do not survive a reboot. macOS is untested.
- Anyone who can write the job files can have a command run, within the checks of J-3.

## Links

- Changes what a stop ends: [ADR 022](../022-drain-before-stopping/)
- Subprocesses of the daemon stay bounded: [ADR 019](../019-bounded-subprocesses/)
- [Jobs API](../../api-reference/jobs/)
