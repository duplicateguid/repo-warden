---
date: '2026-12-28'
title: 'Drain Before Stopping'
draft: false
icon: "hourglass_bottom"
description: 'Let a sync under way finish before the daemon stops or restarts, then stop the rest and wait for it, each step with a time limit that systemd knows of.'
weight: 22
tags: ["architecture", "daemon", "reliability"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-28 |

## Context and Problem Statement

The daemon restarted 5 seconds after an update whatever it was doing, and on a signal it exited without waiting for its background work. A sync could be cut off with a rebase half done. systemd made it worse: by default it signals every process of a service at once, git included. Scans, fixes and dashboard commands have [sessions of their own](../019-bounded-subprocesses/), so Ctrl-C at a terminal did not reach them and they outlived the daemon. How should it end?

## Considered Options

1. **Stop everything at once**, and wait for it to clean up
2. **Wait for everything to finish**
3. **Wait for syncs for a while, then stop everything and wait for that**

## Decision Outcome

Chosen option: **wait, then stop**, for signals and for updates alike. `server.Server.Drain` does all but the last step:

| Step | Limit |
|------|-------|
| Take no more changes. Stop the agents of [assisted rebases](../028-assisted-rebase/) and wait for their rebases to be rolled back | 30 s |
| Let what holds a [repository](../021-one-lock-per-repository/) finish, counted from the start of the step above | 30 s |
| Stop everything that still runs, [background jobs](../035-background-jobs-on-pueue/) apart. Wait for syncs, scans and fixes to clean up | 30 s |
| Wait for requests, with the commands they run, and other background work. Close terminals and files | 15 s |

- Only what holds a repository gets time to finish: being cut off is what harms it, and it is short. A scan, or a fix that is not a background job, can take an hour, and can be started again.
- A second signal skips the wait for what holds a repository. A third ends the process.
- After an update the daemon drains first and then asks systemd for the restart, without waiting for the answer to take effect: systemd waits for the daemon to end, so the daemon must not wait for systemd. If the restart does not come, the daemon exits with an error, on which systemd starts it again.
- The unit has `KillMode=mixed`, so only the daemon is asked to stop, and a `TimeoutStopSec` made from the limits above plus a margin.
- Background work of the server is started in one `internal/background` group, which cancels it and waits for it.
- [Background jobs](../035-background-jobs-on-pueue/) are left running. Each runs in a process of its own under an instance of pueue that is not part of the daemon's service, so neither the daemon nor systemd stops it. The daemon only stops watching them and relaying their output, and the next one takes them up.

### Positive Consequences

- An update or a restart does not cut off a sync that finishes in time, and one that does not gets to undo its rebase.
- Apart from background jobs and the pueue that runs them, nothing that the daemon started in the background outlives it, under systemd or at a terminal.
- A client that never sends its request, or never reads the answer, cannot keep the daemon from ending.

### Negative Consequences

- Stopping or restarting can take up to 90 seconds when a remote does not answer.
- A unit that is already installed has neither setting until `arc daemon install` is run again. An update is safe without them, but `arc daemon restart` still signals git directly, and systemd kills the daemon after the default of the machine, which can be as short as 10 seconds.
- A process that is left in the service when the daemon has ended, such as one that a cantrip started and detached or a shell job that outlived its browser terminal, is killed instead of being asked to stop.
- At a terminal, git shares the session of the daemon when it may ask for a passphrase. The first Ctrl-C then reaches it directly, and can interrupt a sync that the daemon would let finish.
- Dashboard commands and cantrips hold no repository, so those that the daemon runs itself, as it does all of them without the job runtime, and detached cantrips, are stopped without the first wait.

## Links

- Refines [ADR 019](../019-bounded-subprocesses/) and [ADR 021](../021-one-lock-per-repository/)
- [ADR 035](../035-background-jobs-on-pueue/): what a stop leaves running
