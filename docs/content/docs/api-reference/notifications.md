+++
title = "Notifications"
description = "List, mark, delete and configure notifications."
icon = "notifications"
draft = false
toc = true
weight = 313
tags = ["api", "notifications"]
+++

| Method and path | Does |
|-----------------|------|
| `GET /api/notifications?category=&type=&read=&limit=50&offset=0` | `{ "notifications", "total", "unreadCount" }` |
| `GET /api/notifications/unread-count` | `{ "count" }` |
| `POST /api/notifications/read` | `{ "ids": [...] }`; `204` |
| `POST /api/notifications/read-all` | `204` |
| `DELETE /api/notifications` | `{ "ids": [...] }`; `204` |
| `GET /api/notifications/preferences` | The preferences |
| `PUT /api/notifications/preferences` | Replaces them; returns them normalised |
| `GET /api/notifications/metadata` | `{ "categories", "digestWindows", "severities" }` |
| `POST /api/notifications/test` | `{ "category" }` gives `{ "delivered", "desktop", "digested" }` |

Categories are `refresh`, `security`, `command` and `system`. `ids` must not be empty.

```json
{ "id": "...", "type": "security.scan.failed", "severity": "error", "title": "...", "timestamp": "2026-04-05T12:00:00Z", "read": false }
```

A notification may also have `detail`, `repoId`, `actionUrl` and `metadata`. `refresh.blocked`, with `error` severity and `repoId`, is sent when a repository becomes [blocked](../repositories/#blocked-repositories). `session_waiting` is sent when an agent session starts waiting for you, in `system`, with `metadata.sessionId`; it is never held for a digest.
