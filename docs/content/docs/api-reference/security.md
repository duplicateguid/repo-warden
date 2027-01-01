+++
title = "Security Scanning"
description = "Scan a repository for vulnerabilities and fix them."
icon = "security"
draft = false
toc = true
weight = 309
tags = ["api", "security", "ai"]
+++

All paths begin `/api/repos/:id/security`.

| Method and path | Does |
|-----------------|------|
| `GET …/security` | Last scan result; `404` if none |
| `GET …/security/status` | `{ "status", "repoId" }`: `idle`, `building`, `scanning`, `complete` or `failed` |
| `POST …/security/scan` | Starts a scan. Optional `{ "rebuild": false }` skips the build (default `true`) |
| `POST …/security/fix` | Starts or resumes an AI fix |
| `POST …/security/fix/cancel` | `{ "status": "cancelled" }` or `"no_active_fix"` |
| `GET …/security/fix/status` | Server-sent events: `output`, `step`, `done`. See [Following a fix](#following-a-fix) |
| `GET …/security/fix/state` | The running or saved fix, `{ "status": "idle" }` if there is none, or `{ "status": "clearing" }` while one is being removed |
| `DELETE …/security/fix-state` | Cancels a running fix, then removes the saved state and its worktree. See [Clearing a fix](#clearing-a-fix) |

```json
{ "repoId": "home-user-Git-my-project", "branch": "main", "scannedAt": "2026-04-05T12:00:00Z", "status": "complete",
  "summary": { "critical": 0, "high": 1, "medium": 0, "low": 0, "negligible": 0, "total": 1 },
  "vulnerabilities": [{ "package": "example", "installed": "1.0.0", "fixedIn": "1.0.1", "type": "go-module",
    "cve": "CVE-2026-0001", "severity": "High" }] }
```

Scans run one at a time. A scan started here goes ahead of the background ones of the [daily scan](../../dashboard/repository-detail/#daily-scan), and stops one that is running, which runs again afterwards unless yours is of the same repository.

A `failed` result carries `lastCompletedTotal`, the number of vulnerabilities that the last completed scan found, when that is more than zero.

## Fix

```json
{ "cves": ["CVE-2026-0001"], "resume": false, "restart": false }
```

An empty `cves` fixes every finding of the last scan. `restart` discards the previous attempt; a failed attempt is otherwise resumed. Returns `{ "status": "started" }` or `"resumed"`, or `429` when 4 fixes run as [jobs](#a-fix-that-runs-as-a-job) already, whatever their repositories.

A restart that follows a cancellation waits for the cancelled run to end before it removes the worktree and starts.

A fix, resume or restart that is cancelled while it waits for the run before it removes and saves nothing: the previous attempt stays as it was, and can be resumed. Once a restart has begun to remove the previous attempt, a cancellation or a stop of the daemon does not undo that: the restart is saved as failed at its first step.

A resume goes on in the saved worktree at the step that failed. If git cannot say whether the worktree is still the fix's own, the resume fails at that step and can be tried again; it starts over when git answers that the worktree is somebody else's. A git that fails or is stopped is not that answer, and the worktree is left as it is.

A fix works in the worktree `<repo>-security-fix` next to the repository, and leaves anything else already at that path untouched.

A fix for which the AI CLI changed nothing ends as `done` with no pull request. Whether it did is told by the commits that the branch of the worktree has and the base branch does not.

### A fix that runs as a job

With the [job runtime](../jobs/#runtime) a fix is a background job of kind `fix`, and a restart of the daemon leaves it running. The requests here are the same. Without the runtime it runs in the daemon and ends with it, as failed.

- The state has the job's id as `jobId`, and its `output` is that of the last step that began; the event stream has all of it.
- While the job waits for its turn the state is that of a fix at step 1 with no output.
- A cancel answers once the job has ended, which takes up to 10 seconds and then some if it has to be killed. Cancelling the [job](../jobs/) itself does the same.
- A fix whose process was killed is saved as failed by the daemon, and can be resumed.
- The pull request is a draft.
- A cancelled fix raises no notification.

### Clearing a fix

`DELETE …/security/fix-state` waits for a cancelled run to end before it removes anything.

| Response | Meaning |
|----------|---------|
| `200` `{ "status": "cleared" }` | The saved state and the worktree are removed |
| `202` `{ "status": "clearing", "detail" }` | The run has not ended after 20 seconds. The state and the worktree are removed as soon as it does, and no fix can be started before that |
| `409` `{ "error" }` | Refused, and nothing is removed: a fix was started meanwhile, or the job of the fix could not be stopped. `error` says which |

While a clear is under way `GET …/security/fix/state` reports `clearing`. The daemon keeps that in memory only: after a restart it reports whatever is still saved.

### Following a fix

The event stream ends with a `done` event. If it ends without one, for example because the daemon restarted, connect again; the fix may still be running. Each connection sends the output from its first line, so replace what you have instead of adding to it.
