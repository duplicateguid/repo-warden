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

An empty `cves` fixes every finding of the last scan. `restart` discards the previous attempt; a failed attempt is otherwise resumed. Returns `{ "status": "started" }` or `"resumed"`.

A restart that follows a cancellation waits for the cancelled run to end before it removes the worktree and starts.

A fix, resume or restart that is cancelled while it waits for the run before it removes and saves nothing: the previous attempt stays as it was, and can be resumed. Once a restart has begun to remove the previous attempt, a cancellation or a stop of the daemon does not undo that: the restart is saved as failed at its first step.

A resume goes on in the saved worktree at the step that failed. If git cannot say whether the worktree is still the fix's own, the resume fails at that step and can be tried again; it starts over when git answers that the worktree is somebody else's. A git that fails or is stopped is not that answer, and the worktree is left as it is.

A fix works in the worktree `<repo>-security-fix` next to the repository, and leaves anything else already at that path untouched.

### Clearing a fix

`DELETE …/security/fix-state` waits for a cancelled run to end before it removes anything.

| Response | Meaning |
|----------|---------|
| `200` `{ "status": "cleared" }` | The saved state and the worktree are removed |
| `202` `{ "status": "clearing", "detail" }` | The run has not ended after 20 seconds. The state and the worktree are removed as soon as it does, and no fix can be started before that |
| `409` `{ "error" }` | Refused, and nothing is removed: a fix was started meanwhile. `error` says so |

While a clear is under way `GET …/security/fix/state` reports `clearing`. The daemon keeps that in memory only: after a restart it reports whatever is still saved.

### Following a fix

The event stream ends with a `done` event. If it ends without one, for example because the daemon restarted, connect again; the fix may still be running. Each connection sends the output from its first line, so replace what you have instead of adding to it.
