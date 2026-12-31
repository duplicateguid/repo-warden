+++
title = "Plugins"
description = "Manage runes, aspects and cantrips, and browse the codex."
icon = "extension"
draft = false
toc = true
weight = 310
tags = ["api", "plugins", "runes", "aspects", "cantrips", "codex"]
+++

For request and response examples, see the [plugin API](../../plugins/api/).

## Runes and Aspects

Replace `<kind>` with `runes` or `aspects`.

| Method and path | Does |
|-----------------|------|
| `GET /api/<kind>` | `{ "runes": [...] }` or `{ "aspects": [...] }` |
| `GET /api/<kind>/:name` | Details; `404` if unknown |
| `POST /api/<kind>/install` | Installs; `201` with `{ "status", "name", "version" }` |
| `POST /api/<kind>/:name/enable` | Enables |
| `POST /api/<kind>/:name/disable` | Disables; `403` if locked |
| `POST /api/<kind>/:name/update` | `{ "name", "oldVersion", "newVersion", "upToDate", "skipped" }` |
| `DELETE /api/<kind>/:name` | Removes; `403` for a bundled aspect |
| `GET /api/aspects/:name/bundle` | The aspect's entry file |
| `GET /api/aspects/:name/assets/*` | A file from the aspect's directory |

Install body (`source` is required):

```json
{ "source": "<source>", "force": false, "from_source": "", "branch": "" }
```

A list entry:

```json
{ "name": "familiars", "version": "1.0.0", "shortDescription": "...", "enabled": true, "type": "...",
  "core": false, "locked": false, "bundled": true }
```

Rune entries have no `type`, `core` or `bundled`, and may have `subcommands`.

## Cantrips

| Method and path | Does |
|-----------------|------|
| `GET /api/cantrips` | Object keyed by cantrip name |
| `POST /api/cantrips/add` | `201`; `409` if the name exists |
| `POST /api/cantrips/availability` | `{ "repo" }` gives `{ "availability": { "<name>": true } }` |
| `POST /api/cantrips/:name/check` | `{ "repo" }` gives `{ "available": true }` |
| `POST /api/cantrips/:name/run` | Runs it; `repo` may be omitted when its scope is `all` |
| `DELETE /api/cantrips/:name` | Removes; `403` for a core cantrip |

A cantrip that is run goes on when the client leaves. Run answers `{ "results": [Result], "jobs": [Job] }`; a repository that the cantrip does not apply to is in neither list.

- Where the [job runtime](../jobs/) is available, each repository gets a [job](../jobs/) of kind `cantrip`, listed in `jobs`, and the answer does not wait for it. `results` then has the repositories whose job was not made, with the reason in `error`, such as the limit of 3 cantrip jobs in a repository.
- Without it, for a detached cantrip, and for a directory that Arcanum does not manage, the request waits and `results` has each run. When the daemon stops, such a run is stopped with all that it started, and its `error` says so.

`repo` is a repository path. Add takes `name` (no spaces) and `run`, plus optional `description`, `scope` (default `single`), `group`, `output`, `condition`, `reason`, `confirm` and `repos`.

```json
{ "name": "log", "run": "git log --oneline -5", "description": "Recent commits" }
```

A `Result` has its `duration` in nanoseconds:

```json
{ "results": [{ "name": "log", "repo": "/home/user/Git/my-project", "output": "...", "exitCode": 0, "duration": 12000000 }] }
```

## Codex

| Method and path | Returns |
|-----------------|---------|
| `GET /api/codex` | `{ "version", "updated", "runes", "aspects", "cantrips" }` |
| `GET /api/codex/search?q=` | `{ "results": [...] }`; an empty `q` returns everything |
| `POST /api/codex/refresh` | `{ "status": "refreshed", "runes": 3, "aspects": 4, "cantrips": 5 }` (counts) |

An entry has `name`, `description`, `author`, `source`, `tags`, and sometimes `homepage` and `type`.
