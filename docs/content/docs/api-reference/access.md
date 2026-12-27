+++
title = "Access and Errors"
description = "Base URL, auth token, host and origin checks, error format."
icon = "key"
draft = false
toc = true
weight = 301
tags = ["api", "security", "authentication"]
+++

## Base URL

```
https://localhost:8420/api
```

The port comes from the config or the `--port` flag. The server speaks HTTPS unless TLS is disabled (it is by default under WSL), in which case use `http://`. It listens on `127.0.0.1` unless `listen_address` says otherwise.

## Authentication

Every `/api` route except `/api/health` and `/api/version` needs the token, as `Authorization: Bearer <token>` or a `token` query parameter. [WebSockets](../websockets/) take the query parameter only. A missing or wrong token gets `401`.

The daemon makes a new token each time it starts and puts it in the dashboard's `index.html` as `<meta name="arc-auth-token">`.

```bash
TOKEN=$(curl -s https://localhost:8420/ | grep -o 'arc-auth-token" content="[^"]*' | cut -d'"' -f3)
curl -H "Authorization: Bearer $TOKEN" https://localhost:8420/api/repos
```

## Errors

```json
{ "error": "repository not found" }
```

| Status | Meaning |
|--------|---------|
| `200`, `201`, `202`, `204` | Success |
| `400` | Missing or invalid input |
| `401` | Missing or wrong token |
| `403` | Not allowed: command, locked or bundled plugin, core cantrip, WebSocket origin |
| `404` | Repository or other resource not found |
| `409` | Conflict; the message says why |
| `421` | The `Host` header does not name this daemon |
| `429` | Too many concurrent commands |
| `500` | Internal error, such as a failed git command |
| `502` | The AI CLI failed to suggest a label |
| `503` | A needed tool or data is not available, such as `gh` |

## Host and Origin Checks

The `Host` header must be `localhost`, a loopback IP address, the configured `listen_address` (any IP address when it is a wildcard), `arcanum`, or the host of an `allowed_origins` entry. Ports are ignored. Other hosts get `421`.

The bare host `arcanum` is accepted over TLS. Over plain HTTP it is accepted only when `/etc/hosts` contains `127.0.0.1 arcanum` (read at startup) and the daemon is not running under WSL.

## CORS

CORS headers are sent only to origins in `allowed_origins`, and to the origin in the `ARCANUM_DEV_ORIGIN` environment variable when the daemon was started with it. A listed origin can read the auth token and open a terminal.
