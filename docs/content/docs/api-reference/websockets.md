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

### Agent Session

```
wss://localhost:8420/ws/terminal/agent?repoId=<repository id>&kind=<kind>&token=<token>
```

An interactive session of your AI CLI in a tracked repository, for work on its [instruction files](../instructions/). It runs in place of the shell, with the messages above. The session is yours: the agent asks for permissions as your own settings have it, and the server passes no flag that changes them.

The server chooses the program and what it is told first. The program is the [AI CLI](../../dashboard/settings/) that is set, `claude` or `copilot`. Where the user directory of that one is not found and the other's is, it is the other one, as `activeTool` of the [instruction files report](../instructions/) names it. It is looked for on the service's `PATH` with `~/.cargo/bin`, `~/.local/bin`, `~/go/bin`, `~/bin`, `/snap/bin` and `/usr/local/bin` added, where they exist, and the absolute entries of that are also all the `PATH` it is given. It does not go through a login shell, so a `PATH`, `CLAUDE_CONFIG_DIR` or `COPILOT_HOME` that is set only in your shell's profile is not seen. The first prompt is fixed text for the `kind`; other parameters are ignored. The CLI may first ask whether you trust the directory or its MCP servers, and the prompt waits for your answer.

| `kind` | For |
|--------|-----|
| `draft` | Writing instructions where a repository has none |
| `shared_source` | Bringing more than one main instruction file into one `AGENTS.md` |
| `work` | Any other work on the instruction files |

Each prompt says that a new file is an `AGENTS.md` at the root, and never a `CLAUDE.md` or a Copilot file. It also asks the agent to work on a new branch, to ask before it removes a file, and to ask once at the end whether to commit and open a draft pull request. Those of `shared_source` and `work` have it leave files that only Copilot code review reads as they are.

No session starts with the command of a plugin, such as the `claude-md-management` audit, also where that plugin is installed: a repository can define a command or skill of the same name, which the CLI would run instead. The same holds for a command you type in the session.

| Refused with | Why |
|--------------|-----|
| `400` | Unknown `kind` |
| `404` | No tracked repository has that `repoId` |
| `409` | A file of the repository is being shortened by a [pass](../instructions/#passes), or the proposals that wait there could not be deleted |
| `503` | The server has no terminals |

Starting a session deletes the [proposals](../instructions/#proposals) that wait for files of the repository. Until the session ends, none is made, applied or undone there, and `agentRepoIds` of the proposals names the repository.

When the CLI is not found or does not start, the socket opens, sends `{ "type": "error", "data": "<reason>" }` and closes.

Closing the socket ends the agent, as it ends a shell, and the server then reads the instruction files again. An agent that does not end when its terminal is closed has them read once more when it does. Input is queued as for a shell. `{ "type": "exit" }` says that the agent ended by itself, or that the idle limit of 30 minutes closed the session; the files are read again once you close the socket.

## Notifications

```
wss://localhost:8420/ws/notifications?token=<token>
```

The first message has `"type": "connected"`. Each [notification](../notifications/) then arrives as `{ "type": "notification", "data": { ... } }`, possibly with `push` and `inbox` flags saying how it should be shown. `familiar_changed` is a silent one (`"silent": true`) saying sessions or worktree states changed; it is not stored. `refresh.pr.complete` is silent too, and says that the [pull request list](../pull-requests/#list) was fetched again in the background; a `?refresh=true` request sends none.

Nothing is replayed after a dropped connection. When you reconnect, fetch again whatever you keep up to date from these messages.
