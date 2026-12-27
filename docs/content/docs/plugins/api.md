---
title: "Plugin API Reference"
description: "REST endpoints for plugin management."
icon: "api"
draft: false
toc: true
weight: 9
tags:
  - api
  - plugins
  - reference
keywords:
  - runes
  - aspects
  - cantrips
  - codex
---

Use these endpoints to manage plugins from a script while the daemon runs. They sit under `/api/` with the rest of Arcanum's REST API and use the same [authentication](../../api-reference/). The [API reference](../../api-reference/plugins/) lists the same endpoints in brief. From a terminal, the [`arc rune`](../runes/), [`arc aspect`](../aspects/) and [`arc cantrip`](../cantrips/) commands do the same work without the daemon.

## Rune Endpoints

### List Runes

```
GET /api/runes
```

Returns all installed runes with summary info. Bundled runes are listed even when their command is not installed.

**Response:**
```json
{
  "runes": [
    {
      "name": "golem",
      "version": "0.2.0",
      "shortDescription": "Build, deploy, and validate repos with Golem",
      "enabled": true,
      "locked": true,
      "author": "udit",
      "source": { "type": "local" },
      "subcommands": ["build", "deploy", "validate", "repo-version"]
    }
  ]
}
```

### Rune Info

```
GET /api/runes/{name}
```

Returns the list fields plus the manifest details, install path and binary path.

### Install Rune

```
POST /api/runes/install
```

**Body:**
```json
{
  "source": "example-org/arc-git-stats",
  "force": false,
  "from_source": "",
  "branch": "main"
}
```

### Remove Rune

```
DELETE /api/runes/{name}
```

### Enable/Disable Rune

```
POST /api/runes/{name}/enable
POST /api/runes/{name}/disable
```

Disabling a locked rune returns `403`.

### Update Rune

```
POST /api/runes/{name}/update
```

**Response:**
```json
{
  "name": "git-stats",
  "oldVersion": "1.1.0",
  "newVersion": "1.2.0",
  "upToDate": false,
  "skipped": false
}
```

## Aspect Endpoints

### List Aspects

```
GET /api/aspects
```

Returns all installed aspects with summary info.

**Response:**
```json
{
  "aspects": [
    {
      "name": "clusters",
      "version": "0.1.0",
      "shortDescription": "Kubernetes cluster health, deploy tracking, and resource monitoring",
      "enabled": false,
      "type": "dashboard-widget",
      "author": "udit",
      "tabs": [{ "id": "overview", "label": "Overview", "icon": "layout-dashboard" }],
      "core": false,
      "locked": false,
      "bundled": true
    }
  ]
}
```

### Aspect Info

```
GET /api/aspects/{name}
```

### Install Aspect

```
POST /api/aspects/install
```

**Body:** Same shape as rune install. See the [install limitation](../aspects/#installing-your-own-aspect).

### Remove, Enable, Disable, Update

```
DELETE /api/aspects/{name}
POST /api/aspects/{name}/enable
POST /api/aspects/{name}/disable
POST /api/aspects/{name}/update
```

Removing a bundled aspect or disabling a locked one returns `403`.

### Aspect Files

```
GET /api/aspects/{name}/bundle     # the entrypoint bundle
GET /api/aspects/{name}/assets/*   # files in the aspect directory
```

The assets route serves only regular files. Hidden files and directories (such as `.git`), and symlinks that lead to them or out of the aspect directory, get `404`.

## Cantrip Endpoints

```
GET    /api/cantrips          # core and user cantrips, keyed by name
POST   /api/cantrips/add      # add a user cantrip
DELETE /api/cantrips/{name}   # remove a user cantrip (403 for core)
```

`add` takes `name` and `run` (required), plus `description`, `scope`, `group`, `output`, `condition`, `reason`, `confirm` and `repos`. User cantrips are stored in `config.yaml`. `add` answers `201`, or `409` when a user cantrip of that name exists. `add` answers `400` when `run` or `condition` puts a repository placeholder somewhere [quoting cannot protect it](../cantrips/#template-variables).

### Run Cantrip

```
POST /api/cantrips/{name}/run
```

**Body:** `repo` is a repository path. It is required for `scope: single`; without it a `scope: all` cantrip runs on every tracked repo.

```json
{
  "repo": "/home/user/Git/arcanum"
}
```

**Response** (after the command finishes; it is not streamed):
```json
{
  "results": [
    {
      "name": "gc",
      "repo": "/home/user/Git/arcanum",
      "output": "",
      "exitCode": 0,
      "duration": 123456789
    }
  ]
}
```

A cantrip that is refused for a repository is not started: its result has `exitCode` `-1` and an `error` saying why.

### Cantrip Conditions

```
POST /api/cantrips/availability     # all cantrips
POST /api/cantrips/{name}/check     # one cantrip
```

Both take `{"repo": "<path>"}`. They evaluate each cantrip's `condition` and `repos` filter:

```json
{ "availability": { "hard-reset": true, "nuke-untracked": false } }
```

```json
{ "available": true }
```

## Codex Endpoints

```
GET  /api/codex                 # the whole embedded index: runes, aspects, cantrips
GET  /api/codex/search?q=golem  # {"results": [...]}
POST /api/codex/refresh         # reloads the embedded index and returns entry counts
```
