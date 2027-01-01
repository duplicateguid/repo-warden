+++
title = "Jobs"
description = "Background jobs, which run outside the daemon."
icon = "pending_actions"
draft = false
toc = true
weight = 317
tags = ["api", "jobs"]
+++

A job is work that goes on when the page is closed or the daemon restarts. It runs in a process of its own, `arc job run <id>`, which [pueue](https://github.com/Nukesor/pueue) supervises. Its record is a file in `~/.config/arcanum/jobs`. A finished job is kept for 14 days, and no more than the last 200 are. Why it works this way is in [ADR 035](../../adrs/035-background-jobs-on-pueue/).

## Jobs

| Request | Answer |
|---------|--------|
| `GET /api/jobs?repo=` | `{ "jobs": [Job] }`: the unfinished jobs and those kept, newest first. `repo` is optional and takes a repository's id, the `repoId` of a job |
| `GET /api/jobs/:id` | A `Job` |
| `GET /api/jobs/:id/output?from=` | The output, as [server-sent events](#output) |
| `POST /api/jobs/:id/cancel` | The `Job` as it ended. `409` if it had ended already |
| `DELETE /api/jobs/:id` | `204`. Removes a job that has ended, with its output. `409` if it has not ended |
| `GET /api/jobs/runtime` | [What runs jobs](#runtime) |

An id that names no job gets `404`. Ids are random and say nothing about the job.

A `Job`:

| Field | Meaning |
|-------|---------|
| `id`, `kind`, `label` | `kind` is `command`, `cantrip`, `session` or `fix`; the `label` of a cantrip job is the cantrip's name |
| `repoId` | The repository, absent for a job without one |
| `state` | `queued`, `running`, or one of those under [How a Job Ends](#how-a-job-ends) |
| `steps` | `[{ "name", "state", "startedAt", "finishedAt" }]`, `[]` for a job with no parts |
| `createdAt`, `startedAt`, `finishedAt` | RFC 3339; the last two are absent until they happen |
| `taskId` | The task in pueue, absent until it is added |
| `exitCode` | That of the job's program, absent if it did not exit by itself |
| `session` | `{ "tool", "kind", "id" }`, for a `session` job only: the agent, what the session was started for, and the tool's own id of it, absent if it is not known. One without an id cannot be [resumed](../instructions/#start-an-agent-session) |
| `fix` | `{ "step", "prUrl" }`, for a `fix` job only: the number of the step it is at, and its pull request, absent until there is one. All of it is absent until the first step begins. A fix that is `done` without a pull request changed nothing |

What to run, and where, stays in the job's file and is not sent.

A cancel answers when the job has ended. A job that waits is taken out of the queue at once. One that runs is asked to stop and has 10 seconds, after which it is killed. A cancel goes on if the client leaves. A job that finished while it was being cancelled is answered as `done`.

`POST /api/command/run` [starts a `command` job](../sessions-and-commands/#a-command-that-runs-as-a-job). When it has ended, the daemon adds it to the command history, also before the job is deleted or pruned. If the history cannot be written then, the job is removed all the same, and is not in it.

A `session` job is an [agent session](../websockets/#agent-session). [Instructions](../instructions/#start-an-agent-session) starts one. It has no time limit, its terminal is not in its [output](#output), and cancelling it ends the agent, always as `cancelled`. There can be one for each repository and 4 in all.

`POST /api/repos/:id/security/fix` [starts a `fix` job](../security/#a-fix-that-runs-as-a-job). Deleting it removes neither the saved fix nor its worktree.

## Output

```
GET /api/jobs/:id/output?from=<offset>
```

Standard output and standard error arrive as one stream, in the order in which pueue wrote them.

| Event | Data |
|-------|------|
| `output` | `{ "line", "offset" }`: one line without its end, and how many bytes of output there are up to the end of it |
| `done` | The `Job`, which has ended. It is the last event |
| `error` | `{ "message" }`. The output cannot be read further |

The stream follows the job while it runs, and waits for one that is queued. To go on after a disconnect, ask again with `from` set to the last `offset` received; `from` is `0` if absent. A negative `from`, or one past the end of the output, gets `400`.

A stream that ends without `done` or `error` was cut off, as when the daemon stops: the job goes on, and the client asks again. A comment line, `: heartbeat`, is sent after 15 seconds without output.

A line is sent when it ends, or when the job does. One longer than 64 KiB arrives in pieces. Bytes that are not UTF-8 are replaced in `line`; `offset` counts the bytes as they are.

The output of a job is the log file that pueue keeps of its task. **It has no size limit**, and it stays until the job is deleted or pruned.

## Runtime

```
GET /api/jobs/runtime
```

| Field | Meaning |
|-------|---------|
| `present` | `pueue` and `pueued` are installed |
| `version` | That of `pueue`, absent if unknown. Supported: `>=4.0.0, <4.1.0` |
| `running` | Arcanum's own `pueued` answers. It is started when a job first needs it, so `false` alone does not mean that jobs cannot run |
| `reason` | Why jobs cannot run, as when they are [switched off](../../configuration/repositories-and-sync/#jobsenabled), or why `pueued` did not start the last time it was tried. Absent if nothing is known to be wrong |

This request starts nothing.

## Events

The daemon raises at most one [notification](../../configuration/notifications/) for a job that ends, by its `kind`, its `state` and how long it ran, from its `startedAt` to its `finishedAt`. A job that was cancelled raises none. A job that ended while no daemon ran is reported when the next one starts.

- A `command` job raises `command.complete`, in the `command` category, as a command that runs under its request does: only if it ran for 30 seconds or more, with `exitCode` and `duration` in its `metadata`. The severity is `error` for an exit code other than zero, which includes `-1` for a command with none, and `info` otherwise. A command job that never started raises nothing. No `command` job raises `job.ended`.
- A `cantrip` job raises `job.ended` if it failed, was interrupted, or ran for 30 seconds or more. A quick one that succeeds raises nothing.
- A `fix` job raises `security.fix.complete` or `security.fix.failed`, in the `security` category, as a fix that runs in the daemon does, and never `job.ended`.
- A job of any other kind raises `job.ended` however it ended. A session that you end is cancelled, and raises none.

`job.ended` is in the `job` category, with the job's `jobId` and `state` in its `metadata`: `success` for `done`, `error` for `failed` and `warning` for `interrupted`.

## How a Job Ends

| State | Meaning |
|---|---|
| `done` | It succeeded, even if a cancel was asked for while it was finishing. |
| `failed` | It ended with an error of its own, or could not be queued. |
| `cancelled` | A cancel was asked for, and it was stopped or removed from the queue before it finished. |
| `interrupted` | It was stopped with no cancel asked for, as by a logout or a reboot, or it vanished without saying how it ended. |

The daemon saves the request to cancel in the job's record before it signals the process that runs the job. A signal alone never makes a job `cancelled`. A job that did not succeed, with a cancel asked for, is `cancelled`, even if its program ended with an error before the process that runs the job had heard of the signal.

A logout or a reboot signals that process and its programs at once, and a program can end first. When a signal ends a program, the process waits up to a second to be signalled itself before it records the job as `failed`. A program that handles the signal and exits with an error of its own leaves the job `failed`.

A job whose process is gone is ended as `interrupted`, or `cancelled` if that was asked for, also while pueue cannot be used.

## Report a Change

```
POST /api/jobs/:id/changed
```

For the process that runs a job: it tells the daemon that the job's record has changed, so that the daemon reads it now and not a few seconds later. The request has no body. Answers `204`, or `404` when there is no such job.
