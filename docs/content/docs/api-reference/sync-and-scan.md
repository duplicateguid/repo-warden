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

An entry that could not be synced carries `error`.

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

`missing` lists roots that no longer exist; their repositories are kept. `400` when the path is not a directory, no root is configured, or no root exists.

## Post-Sync

```
POST /api/post-sync
```

Body `{ "updatedRepoIds": ["..."] }`. Starts ecosystem detection and security scans for those repositories in the background. Returns `202` with `{ "status": "accepted" }`.
