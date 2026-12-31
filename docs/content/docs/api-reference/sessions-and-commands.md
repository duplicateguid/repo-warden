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

A command runs as a [background job](../jobs/) if there is a [runtime](../jobs/#runtime) for them and `repo` is one of these. Any other command runs under its request.

| `repo` | Runs in |
|--------|---------|
| A repository in Arcanum's configuration | The repository |
| `/tmp`, which stands for no repository | The directory for temporary files, as a job without a `repoId` |

The command must start with `arc `, `git `, `gol `, `kubectl ` or `helm ` and have no newlines, chaining or substitution, else `403`. `429` when too many commands are running; the jobs of a repository that wait count too. The response is a server-sent event stream:

```
event: output
data: {"line":"On branch main","stream":"stdout"}

event: done
data: {"entryId":"9f2c4e1ab07d5836","exitCode":0,"duration":"0.2s"}
```

`entryId` is the `id` of the command's entry in the history. An `error` event carries `message`.

### A Command That Runs as a Job

```
event: job
data: {"id":"k3v0q…","kind":"command","label":"git status","state":"queued", …}

event: output
data: {"line":"On branch main","stream":"stdout","offset":15}
```

- The first event is `job`, with the [`Job`](../jobs/#jobs). A response without it is that of a command that runs under its request.
- Closing the connection does not stop the command, nor does a restart of the daemon. To stop it, [cancel the job](../jobs/#jobs).
- A stream that ends with neither `done` nor `error` was cut off. Go on with the [output of the job](../jobs/#output), with `from` set to the last `offset`. Its `done` has the `Job` instead: the `entryId` is the job's `id`.
- Standard output and standard error arrive as one, and `stream` is always `stdout`. A line longer than 64 KiB arrives in pieces.
- The daemon adds the command to the history once, when the job has ended, whether or not anyone was reading and also if it ended while no daemon ran. If the history cannot be written, it tries again every minute, and a job that is deleted or pruned meanwhile is not in it. The entry has the end of a long output, at most a fifth of `max_session_size_mb` (about 400 KiB by default), after a line that says that earlier output was left out; the job keeps all of it. If the output cannot be read, the daemon tries again every minute until 10 minutes after the command ended, and then adds the entry without it, with a line that says so. A job that is deleted in that time is added that way at once. A command that was cancelled after it started is added too, with `exitCode` `-1` if it did not exit by itself. One that never started is not, and its `entryId` is empty.

### A Command That Runs Under Its Request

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
