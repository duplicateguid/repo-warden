+++
title = "Sync and Scan"
description = "Sync every repository, rescan roots and follow auto-refresh."
icon = "sync"
draft = false
toc = true
weight = 303
tags = ["api", "sync", "scan"]
+++

## Sync All

```
POST /api/sync
POST /api/refresh
```

Both sync every tracked repository as [Sync Repository](../repositories/#sync-repository) does. Those in `auto_sync_excluded_repos` are reported as `skipped`, and so are those that are [being changed already](../repositories/#one-change-at-a-time). `/api/refresh` also records the outcome as the last refresh, and returns `400` when no repository is tracked.

```json
[{ "repoId": "home-user-Git-my-project", "name": "my-project", "result": { "status": "synced", "detail": "fast-forwarded main" } }]
```

With the [assisted rebase](../../cli-reference/sync/#assisted-rebase) on, these hand conflicts to an agent too, but not one that an agent failed at before.

An entry that could not be synced carries `error`. One whose sync is [blocked](../repositories/#blocked-repositories) has the `status` `blocked` and `result.blocked`, and counts as an error of the refresh. Several repositories are synced at once; the entries are in the order of the tracked repositories.

### What follows a sync

Every sync of the daemon, whether from these requests, for [one repository](../repositories/#sync-repository) or on the [schedule](../../configuration/repositories-and-sync/#automatic-sync), queues a security scan for a repository only when it changed something there: the checked-out commit is another one, a merged branch was removed, or commits were pushed. A golem repository is built first, so that its SBOMs match the code. The push of an [assisted rebase](../../cli-reference/sync/#assisted-rebase) is followed in the same way. That also goes for a sync that ended as `failed` or `blocked` after it had moved the branch.

A sync neither builds nor scans a repository in which nothing changed, also when it was never scanned or its last scan failed; the [daily scan](../../dashboard/repository-detail/#daily-scan) covers those. Uncommitted changes, and a fetch that only moved other branches, do not count. Scans run one at a time, and the daily scan's wait for all others.

## Refresh Status

```
GET /api/refresh-status
```

```json
{ "enabled": true, "interval": 30, "running": true, "lastRefreshed": "2026-04-03T12:00:00Z",
  "lastResult": { "totalRepos": 10, "totalUpdated": 2, "totalUpToDate": 7, "totalSkipped": 0,
    "totalNoUpstream": 1, "totalErrors": 0, "finishedAt": "2026-04-03T12:00:05Z" } }
```

`interval` is in minutes. `running` says whether syncs are scheduled; it is `false` when the interval is `0` and once the daemon is stopping. `lastRefreshed` and `lastResult` are absent until there is one.

## Scan

```
POST /api/scan
```

With `{ "path": "~/Git" }`, scans that directory and remembers it as a scan root. With no body, rescans every root.

```json
{ "found": 25, "added": 3, "removed": 1, "repos": ["/home/user/Git/project-alpha"], "missing": [] }
```

Afterwards a security scan is queued for each repository found that was never scanned or whose last scan failed, and the [instruction files](../instructions/) are listed again.

`missing` lists roots that no longer exist; their repositories are kept. `400` when the path is not a directory, no root is configured, or no root exists.

## Post-Sync

```
POST /api/post-sync
```

For repositories that something other than the daemon has changed, such as `arc sync`: the syncs above do this by themselves. Body `{ "updatedRepoIds": ["..."] }`. Starts ecosystem detection and security scans for those repositories in the background. Returns `202` with `{ "status": "accepted" }`.
