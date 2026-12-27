+++
title = "Stats and Achievements"
description = "Golem run stats, achievements and local usage counts."
icon = "trophy"
draft = false
toc = true
weight = 312
tags = ["api", "stats", "achievements", "golem"]
+++

## Golem Stats

```
GET /api/repos/:id/golem-stats?days=30
```

The golem runs saved on this machine. `days=0` covers everything; the default is 30. The dashboard's Achievements view is built from this endpoint, one repository at a time.

```json
{ "available": true,
  "summary": {
    "days": 30, "runs": 28, "passRate": 85, "totalSeconds": 370, "typicalCommand": "build", "typicalSeconds": 21.6,
    "latest": [{ "at": "2026-12-24T10:00:00Z", "seconds": 21.6, "passed": true }],
    "longestSeconds": 28.2, "latestFailed": 1,
    "slowest": [{ "name": "Generate SBOM", "seconds": 10.4 }],
    "failsMost": [{ "name": "Build", "count": 4 }],
    "achievements": [{ "id": "ten-in-a-row", "title": "Ten in a row", "description": "ten passing runs without a failure",
      "earned": true, "progress": 1, "detail": "best 10", "group": "runs", "tier": "bronze",
      "tiers": ["bronze", "silver", "gold"], "icon": "<svg ...>", "earnedAt": "2026-12-20T10:30:00Z" }]
  },
  "golem": { "runs": {}, "reliability": {}, "timing": {}, "security": {} } }
```

`available` is false when golem has saved nothing. `golem` holds the sections of [`gol stats --json`](https://github.com/duplicateguid/golem-plugins/tree/main/projects/golem-stats#json). When `gol` or its `stats` plugin is missing or too old, `golem` is absent and achievements have no `group`, `tier`, `tiers`, `icon` or `earnedAt`. `earnedAt` needs `golem-stats` 1.4.0 or later.

## Usage Stats

A local record of features used, errors and cantrip runs. Nothing is sent anywhere.

| Method and path | Does |
|-----------------|------|
| `GET /api/stats?days=14` | The record; `days` (1 to 90) sizes the per-day totals |
| `POST /api/stats/events` | Records one event; `204` |
| `DELETE /api/stats` | Forgets everything; `204` |

```json
{ "kind": "feature", "name": "Repositories view" }
```

An error event is `{ "kind": "error", "source": "API", "message": "..." }`. `GET` returns:

```json
{ "since": "2026-12-10T08:00:00Z",
  "features": [{ "name": "Repositories view", "count": 412, "last": "2026-12-24T12:00:00Z" }],
  "errors": [{ "source": "API", "message": "unauthorized", "count": 1, "last": "2026-12-24T11:56:00Z" }],
  "cantrips": [{ "name": "fetch-all", "runs": 21, "failed": 9, "medianMs": 8200, "last": "2026-12-24T09:00:00Z" }],
  "days": [{ "date": "2026-12-24", "count": 70 }] }
```
