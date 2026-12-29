+++
title = "Cluster Aspect"
description = "Kubernetes cluster health, deploy tracking, and resource monitoring."
icon = "cloud"
draft = false
toc = true
weight = 6
tags = ["clusters", "kubernetes", "aspect", "deploy", "health"]
+++

The **Cluster Aspect** adds a Clusters view to the dashboard: the health of the active Kubernetes cluster, its Helm releases, and which of your repositories are ahead of what is deployed. It is not a Kubernetes dashboard. There is no resource editing and no namespace browser.

It ships with Arcanum and is **off by default**, because it needs a cluster to talk to.

## Turn it on

1. Install what it needs:

| Requirement | Needed for |
|-------------|------------|
| [`gol`](https://github.com/duplicateguid/golem) on `PATH` | Cluster switching, context status, chart versions, deploy drift |
| `gol plugin install semver` | `gol repo-version`, which resolves the version of each repository |
| `gol plugin install cluster` | Switching clusters and the context status |
| `kubectl` and `helm` | Health data, the release list and drift detection |

2. Add a cluster with `gol cluster add`.
3. Enable the aspect from **Codex** (the power button on `clusters`) or with `arc aspect enable clusters`.
4. Select the **Clusters** icon in the dock.

While the aspect is off, the dock icon, the `/clusters` page and the **Cluster Poll Interval** setting are hidden. It can be turned off again but not removed.

## Where clusters come from

Clusters come from Golem's `config.yaml`; Arcanum does not edit it. Arcanum reads the first file that exists among:

1. `$GOLEM_CONFIG_DIR/config.yaml`
2. `$XDG_CONFIG_HOME/golem/config.yaml` (only when `XDG_CONFIG_HOME` is absolute)
3. `~/.config/golem/config.yaml`
4. `~/.golem/config.yaml`

```yaml
active-cluster: staging
clusters:
  staging:
    kube-context: staging-admin@kubernetes
    registries:
      - registry.example.com
```

For each cluster Arcanum shows the name, kube-context and registries, sorted by name. The list loads whether or not the `cluster` plugin is installed. Add and remove entries with `gol cluster add` and `gol cluster delete`.

## Using the view

The view has four subtabs: [Overview](#overview), [Deploys](#deploys), [Health](#health) and **Output**, which shows the output of a cluster switch. The data is fetched when the view opens, is kept while it stays open, and is read again every [`cluster_poll_interval`](#refresh-interval) seconds while the tab is visible.

## Overview

A banner says whether the cluster is healthy. A warning or critical banner opens the Health subtab when selected.

| State | When | Example text |
|-------|------|--------------|
| Healthy | No failed or pending pods, all nodes ready | `All systems healthy` |
| Warning | Pending pods or nodes not ready | `2 pods pending` |
| Critical | Failed pods | `3 pods failing, 1 node not ready` |

Below it are three counts: ready **Nodes**, running **Pods** (with pending and failed counts), and the releases updated today under **Deploys**.

The **Active cluster** card shows the name, kube-context and registries of Golem's `active-cluster`. Below that, each tracked repository that has Helm charts is listed with its charts and their versions.

In the Tarot skin (the default) the overview also shows a card for each node with its CPU and memory use, and tables of problem pods and warning events. In the Ledger skin those are on the Health subtab only, and a repository's charts open when you select it.

### Context badge

A badge next to the active cluster's name reports whether that cluster and the kubectl current-context agree, as given by `gol cluster status --json`:

| `status.state` | Badge | Also shown |
|----------------|-------|------------|
| `aligned` | Context aligned | |
| `drifted` | Context drifted | The current and expected contexts, and a **Switch context** button that runs `gol cluster switch <active>` |
| `unknown` | Context unknown | |
| `not-applicable` | none | |
| `no-active-cluster` | none | |
| `unavailable` | none | A hint to run `gol plugin install cluster`; the cluster switcher is disabled |

`unavailable` means the status command could not run or printed no usable JSON. The usual cause is a missing `cluster` plugin; a missing `gol` or a run longer than 8 seconds reports the same state.

The status is read when the Clusters view opens and after a successful switch. It is not polled, so a context changed outside Arcanum shows up the next time the view is opened. The Kubernetes data below always uses the active cluster's kube-context, even when kubectl has drifted from it.

### Switching clusters

With more than one cluster configured, the bottom of the Overview subtab lists them all. Selecting one runs `gol cluster switch <name>` and streams it to the Output subtab. When it succeeds, the cluster list and context status reload; health and deploy data follow at the next poll.

### Which charts belong to a repository

Arcanum scans `helm-charts/*/Chart.yaml` and `helm-charts/*/charts/*/Chart.yaml` in each tracked repository. A repository that renames `helm-charts` in its [`.golem.yaml`](https://github.com/duplicateguid/golem/blob/main/docs/content/docs/configuration/golem-yaml.md) (`dirs.helm-charts`) is scanned there instead. A chart's version is the output of `gol repo-version` in that repository; if the command fails or takes longer than 10 seconds, the `version` in `Chart.yaml` is used.

## Deploys

**Stale Deployments** lists each release whose deployed chart version differs from the version of the repository that holds the chart. The section is hidden when there is none. A repository whose version could not be read in time is not compared.

**Recent Releases** shows up to 20 releases from `helm list -A`, each with its name, revision, app version, namespace and chart. A release whose status is not `deployed` is marked ✗.

## Health

**Problem Pods** are those not `Running` and ready (completed pods are left out). `CrashLoopBackOff`, `Error` and `OOMKilled` are marked critical, everything else as a warning. Each has these actions, whose output appears below:

- **View Logs**: `kubectl logs --tail=100`
- **Describe**: `kubectl describe pod`
- **Delete Pod**: `kubectl delete pod` after you confirm, offered only for `CrashLoopBackOff` pods

**Warning Events** shows the last 15 warning events. Those older than an hour are collapsed.

**Node Resources** shows CPU and memory per node from `kubectl top nodes`, which needs metrics-server. A bar turns amber at 60% and red at 85%, and is marked ⚠ from 80%.

## When something is missing

The view still lists and switches clusters without `kubectl` or `helm`:

| Condition | Behavior |
|-----------|----------|
| kubectl not found | The Overview, Deploys and Health subtabs show a banner |
| helm not found | No releases or drift are listed |
| The cluster does not answer within 30 seconds | Health is shown as unavailable |
| A cluster data request fails | Health is shown as unavailable ("Failed to fetch") |
| `cluster` plugin not installed | Clusters are listed, an install hint is shown and switching is disabled |
| No golem `config.yaml`, or it cannot be parsed | `GET /api/golem/clusters` returns `500` and the view shows the error |
| No repos with charts | The application list is hidden and no drift is reported |

## Refresh interval

```yaml
# ~/.config/arcanum/config.yaml
cluster_poll_interval: 300   # seconds, default 300 (5 min), 0 = disabled
```

Settings has the same option as a slider (0 to 1800 seconds, step 60). See [Configuration](../../configuration/).

## Aspect Manifest

```yaml
apiVersion: arcanum.dev/v1
name: clusters
version: 0.1.0
shortDescription: "Kubernetes cluster health, deploy tracking, and resource monitoring"
author: udit
type: dashboard-widget
tabs:
  - id: overview
    label: Overview
    icon: layout-dashboard
  - id: deploys
    label: Deploys
    icon: rocket
  - id: health
    label: Health
    icon: heart-pulse
  - id: output
    label: Output
    icon: terminal
```

The bundled manifest also sets `entrypoint: inline` and `enabled: false`. It is used for metadata and discovery; the view itself is built into Arcanum.

## See also

- [Aspects](../aspects/)
- [API Reference](../../api-reference/): the `/api/golem/clusters` and `/api/cluster/` endpoints behind this view
