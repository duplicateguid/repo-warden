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
| `GET /api/version` | `{ "version": "...", "capabilities": { ... } }` (no token) |
| `GET /api/version/changelog?tag=` | `{ "body": "<release notes>" }`; `tag` defaults to the running version |
| `POST /api/update` | `{ "status": "updated", "version": "..." }` or `"up_to_date"`; `409` with an `error` where `in_app_update` is `false` (macOS) |

`capabilities` says which platform-dependent features work on the server's operating system. Linux has all of them; macOS has none.

| Field | Meaning |
|-------|---------|
| `os` | The operating system, `linux` or `darwin` |
| `service_management` | The server can run as a service that `arc daemon` controls |
| `in_app_update` | The server can replace its own binary and restart into it |
| `bare_url` | The dashboard can be served without a port in its URL |
| `zellij_reaper` | Orphaned zellij processes can be found and stopped |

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
