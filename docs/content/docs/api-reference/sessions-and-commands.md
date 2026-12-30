+++
title = "Commands and History"
description = "Run a command and read a repository's saved history."
icon = "terminal"
draft = false
toc = true
weight = 308
tags = ["api", "terminal", "cantrips"]
+++

## Run a Command

```
POST /api/command/run
```

`command` and `repo` are required; `tab` (default `terminal`) and `source` (default `manual`) label the history entry.

```json
{ "command": "git status", "repo": "/home/user/Git/my-project" }
```

The command must start with `arc `, `git `, `gol `, `kubectl ` or `helm ` and have no newlines, chaining or substitution, else `403`. `429` when too many commands are running. The response is a server-sent event stream:

```
event: output
data: {"line":"On branch main","stream":"stdout"}

event: done
data: {"entryId":"9f2c4e1ab07d5836","exitCode":0,"duration":"0.2s"}
```

`entryId` is the `id` of the command's entry in the history. An `error` event carries `message`.

Closing the connection stops the command and everything it started, and nothing is saved to the history. A command is also stopped after an hour: the last output line then says so and `exitCode` is `-1`. The same goes for one that runs when the daemon stops. A process that the command left running in the background is not waited for, and is ended by `SIGPIPE` if it writes to the output more than 2 seconds after the command has ended. When 16 MiB of output waits to be read, the command waits for the client, as long as the client reads. If the client reads nothing for 30 seconds, the oldest waiting lines are cut instead, and a last output line, on `stderr`, says how many. The history has the same lines.

## History

| Method and path | Does |
|-----------------|------|
| `GET /api/repos/:id/session` | The repository's history |
| `GET /api/repos/:id/session/recent?n=10` | The last `n` entries (default 10) |
| `DELETE /api/repos/:id/session` | Clears it; `{ "status": "ok" }` |

```json
{ "repo_id": "home-user-Git-my-project", "repo_path": "/home/user/Git/my-project",
  "entries": [{ "id": "a1b2c3d4", "timestamp": "2026-04-05T12:00:00Z", "tab": "terminal", "command": "git status",
    "output": [{ "text": "On branch main", "stream": "stdout" }], "exit_code": 0, "duration": "0.2s", "source": "manual" }],
  "updated_at": "2026-04-05T12:00:00Z" }
```

An entry with `"trimmed": true` had its output removed to save space.
