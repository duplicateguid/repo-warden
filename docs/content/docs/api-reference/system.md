+++
title = "Version and Docs Server"
description = "Health, version, self-update and serving a repository's Hugo docs."
icon = "info"
draft = false
toc = true
weight = 314
tags = ["api", "update", "daemon"]
+++

## Health and Version

| Method and path | Returns |
|-----------------|---------|
| `GET /api/health` | `{ "status": "ok" }` (no token) |
| `GET /api/version` | `{ "version": "..." }` (no token) |
| `GET /api/version/changelog?tag=` | `{ "body": "<release notes>" }`; `tag` defaults to the running version |
| `POST /api/update` | `{ "status": "updated", "version": "..." }` or `"up_to_date"` |

```bash
curl https://localhost:8420/api/health
```

After an update the systemd service notifies, waits 5 seconds, [lets a sync finish](../../cli-reference/daemon/#arc-daemon-start-stop-restart) and restarts.

While the daemon is stopping or restarting, requests other than `GET` get `503` with the error `Arcanum is stopping or restarting`.

## Docs Server

Arcanum runs `hugo serve` for one repository at a time, one with a Hugo config under `docs/` (`hasDocs: true`).

| Method and path | Does |
|-----------------|------|
| `GET /api/docs` | Current state |
| `POST /api/repos/:id/docs` | Serves a repository, stopping any other |
| `DELETE /api/docs` | Stops |

```json
{ "status": "running", "repoId": "home-user-git-site", "repoName": "site", "url": "http://localhost:1313/" }
```

`status` is `stopped`, `starting`, `running` or `failed` (with `error`). `POST` returns `400` for a repository without Hugo docs.
