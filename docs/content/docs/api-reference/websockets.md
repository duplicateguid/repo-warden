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
wss://localhost:8420/ws/terminal/agent?job=<job id>&token=<token>
```

Attaches to an interactive session of your AI CLI that a [background job](../jobs/) holds, with the messages above. It never starts one: [Start an Agent Session](../instructions/#start-an-agent-session) does. Closing the socket leaves the session as it is.

The first message is `session`. Then comes a binary message that resets the terminal and has the last 256 KB of output, and after it what is printed from then on. Send the size of your terminal first: the program then draws itself again.

| Last message | Meaning |
|--------------|---------|
| `{ "type": "exit" }` | The session has ended. It is also the only message when you attach to one that has |
| `{ "type": "taken_over", "data": "<text>" }` | Another page has attached. The session goes on there, so do not attach again by yourself |
| `{ "type": "error", "data": "<reason>" }` | The session could not be reached within 5 seconds, or too much input waited. In the latter case the last of the input was left out. Attach again |

The server closes the socket after any of them. A socket that closes without one was cut off, as when the daemon restarts: attach again. `404` when no session has that job id.

The [job](../jobs/) says whether the session still runs, and [cancelling](../jobs/#jobs) it ends the session.

#### Without Background Jobs

```
wss://localhost:8420/ws/terminal/agent?repoId=<repository id>&kind=<kind>&token=<token>
```

Starts a session that ends with the socket, for a machine that cannot run jobs. It is a session for work on the [instruction files](../instructions/) of a tracked repository.

#### What Runs

It is the same with and without jobs. The program runs in place of the shell. The session is yours: the agent asks for permissions as your own settings have it, and the server passes no flag that changes them.

The server chooses the program and what it is told first. The program is the [AI CLI](../../dashboard/settings/) that is set, `claude` or `copilot`. Where the user directory of that one is not found and the other's is, it is the other one, as `activeTool` of the [instruction files report](../instructions/) names it. It is looked for on the service's `PATH` with `~/.cargo/bin`, `~/.local/bin`, `~/go/bin`, `~/bin`, `/snap/bin` and `/usr/local/bin` added, where they exist, and the absolute entries of that are also all the `PATH` it is given. It does not go through a login shell, so a `PATH` that is set only in your shell's profile is not seen. In a job, `CLAUDE_CONFIG_DIR`, `COPILOT_HOME`, `AQUA_GLOBAL_CONFIG` and `AQUA_ROOT_DIR` are taken from your login shell if the job lacks them, and nothing else is: an API key in the environment does not reach it. The first prompt is fixed text for the `kind`; other parameters are ignored. The CLI may first ask whether you trust the directory or its MCP servers, and the prompt waits for your answer.

| `kind` | For |
|--------|-----|
| `draft` | Writing instructions where a repository has none |
| `shared_source` | Bringing more than one main instruction file into one `AGENTS.md` |
| `work` | Any other work on the instruction files |

Each prompt says that a new file is an `AGENTS.md` at the root, and never a `CLAUDE.md` or a Copilot file. It also asks the agent to work on a new branch, to ask before it removes a file, and to ask once at the end whether to commit and open a pull request that is ready for review. Those of `shared_source` and `work` have it leave files that only Copilot code review reads as they are.

No session starts with the command of a plugin, such as the `claude-md-management` audit, also where that plugin is installed: a repository can define a command or skill of the same name, which the CLI would run instead. The same holds for a command you type in the session.

Without jobs, a request is refused with:

| Status | Why |
|--------------|-----|
| `400` | Unknown `kind` |
| `404` | No tracked repository has that `repoId` |
| `409` | A file of the repository is being shortened by a [pass](../instructions/#passes), or the instruction files could not be read |
| `503` | The server has no terminals |

The [proposals](../instructions/#proposals) that wait for files of the repository stay. Until the session ends, none is made, applied or undone there, and `agentRepoIds` of the proposals names the repository.

When the CLI is not found or does not start, the socket opens, sends `{ "type": "error", "data": "<reason>" }` and closes.

Without jobs, closing the socket ends the agent, as it ends a shell, and the server then reads the instruction files again. An agent that does not end when its terminal is closed has them read once more when it does. Input is queued as for a shell. `{ "type": "exit" }` says that the agent ended by itself, or that the idle limit of 30 minutes closed the session; the files are read again once you close the socket.

## Notifications

```
wss://localhost:8420/ws/notifications?token=<token>
```

The first message has `"type": "connected"`. Each [notification](../notifications/) then arrives as `{ "type": "notification", "data": { ... } }`, possibly with `push` and `inbox` flags saying how it should be shown. `familiar_changed` is a silent one (`"silent": true`) saying sessions or worktree states changed; it is not stored. `refresh.pr.complete` is silent too, and says that the [pull request list](../pull-requests/#list) was fetched again in the background; a `?refresh=true` request sends none.

Nothing is replayed after a dropped connection. When you reconnect, fetch again whatever you keep up to date from these messages.
