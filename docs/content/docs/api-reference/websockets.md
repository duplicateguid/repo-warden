+++
title = "WebSockets"
description = "The terminal and live notification sockets."
icon = "cable"
draft = false
toc = true
weight = 315
tags = ["api", "websocket", "terminal", "notifications"]
+++

Both sit outside `/api` and take the token as `?token=`. A browser `Origin` must be the same origin (scheme included), in `allowed_origins` or the development origin; otherwise `403`. Clients without an `Origin` are accepted.

## Terminal

```
wss://localhost:8420/ws/terminal?repo=<repository path>&token=<token>
```

A shell in a tracked repository. Send keystrokes as binary messages, and resize with a text message:

```json
{ "type": "resize", "data": { "cols": 120, "rows": 40 } }
```

The server sends `{ "type": "session", "data": "<id>" }`, then output as binary messages, and `{ "type": "exit" }` when the shell ends.

Input that the program does not read yet waits on the server, in order, and none of it is left out. When more than 4 MiB wait, the server ends the session: it sends `{ "type": "error", "data": "<reason>" }`, with no `exit`, and closes the socket with code `1009`. A message that nothing waits before is taken whole, up to 16 MiB; a larger one closes the socket with `1009` and no reason. What is still waiting when you close the socket is written for another 250 ms.

## Notifications

```
wss://localhost:8420/ws/notifications?token=<token>
```

The first message has `"type": "connected"`. Each [notification](../notifications/) then arrives as `{ "type": "notification", "data": { ... } }`, possibly with `push` and `inbox` flags saying how it should be shown. `familiar_changed` is a silent one (`"silent": true`) saying sessions or worktree states changed; it is not stored. `refresh.pr.complete` is silent too, and says that the [pull request list](../pull-requests/#list) was fetched again in the background; a `?refresh=true` request sends none.

Nothing is replayed after a dropped connection. When you reconnect, fetch again whatever you keep up to date from these messages.
