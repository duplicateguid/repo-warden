+++
title = "Jobs"
description = "Background jobs, which run outside the daemon."
icon = "pending_actions"
draft = false
toc = true
weight = 317
tags = ["api", "jobs"]
+++

A job is work that goes on when the page is closed or the daemon restarts. It runs in a process of its own, `arc job run <id>`, which [pueue](https://github.com/Nukesor/pueue) supervises. Its record is a file in `~/.config/arcanum/jobs`. A finished job is kept for 14 days, and no more than the last 200 are.

## How a Job Ends

| State | Meaning |
|---|---|
| `done` | It succeeded, even if a cancel was asked for while it was finishing. |
| `failed` | It ended with an error of its own, or could not be queued. |
| `cancelled` | A cancel was asked for, and it was stopped or removed from the queue before it finished. |
| `interrupted` | It was stopped with no cancel asked for, as by a logout or a reboot, or it vanished without saying how it ended. |

The daemon saves the request to cancel in the job's record before it signals the process that runs the job. A signal alone never makes a job `cancelled`.

A logout or a reboot signals that process and its programs at once, and a program can end first. So when a signal ends a program, the process waits up to a second to be signalled itself before it records the job as `failed`.

## Report a Change

```
POST /api/jobs/:id/changed
```

For the process that runs a job: it tells the daemon that the job's record has changed, so that the daemon reads it now and not a few seconds later. The request has no body. Answers `204`, or `404` when there is no such job.
