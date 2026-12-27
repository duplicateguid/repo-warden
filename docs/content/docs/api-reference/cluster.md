+++
title = "Cluster"
description = "Golem clusters and the health of the active one."
icon = "dns"
draft = false
toc = true
weight = 311
tags = ["api", "clusters", "kubernetes", "golem"]
+++

## List Golem Clusters

```
GET /api/golem/clusters
```

```json
{ "active": "staging",
  "clusters": [{ "name": "staging", "kubeContext": "staging-admin@kubernetes", "registries": ["registry.example.com"] }],
  "status": { "state": "drifted", "currentContext": "dev-admin@kubernetes",
    "expectedContext": "staging-admin@kubernetes", "remedy": "run: gol cluster switch staging" } }
```

`state` comes from `gol cluster status`: `aligned`, `drifted`, `unknown`, `not-applicable`, `no-active-cluster` or `unavailable` (the command or the `cluster` plugin is missing). `500` when golem's `config.yaml` is missing or unreadable; see the [Cluster Aspect](../../plugins/cluster-aspect/).

## Health

These use `kubectl` and `helm` against the active cluster's context.

| Method and path | Returns |
|-----------------|---------|
| `GET /api/cluster/health` | `{ "available", "error", "nodes", "pods" }` |
| `GET /api/cluster/pods/problems` | `{ "available", "pods" }` |
| `GET /api/cluster/nodes/resources` | `{ "available", "nodes" }` |
| `GET /api/cluster/events` | `{ "available", "events" }`, warnings only |
| `GET /api/cluster/charts` | `{ "charts" }` found in tracked repositories |
| `GET /api/cluster/helm/releases` | `{ "available", "releases" }` |
| `GET /api/cluster/deploys/drift` | `{ "available", "drifts" }`, deployed against source versions |

```json
{ "available": true, "nodes": { "total": 3, "ready": 3 }, "pods": { "running": 40, "pending": 0, "failed": 0, "total": 40 } }
```

A missing tool gives `200` with `"available": false` and `error`.
