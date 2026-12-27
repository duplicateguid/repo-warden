+++
title = "Cluster Aspect"
description = "Kubernetes cluster health, deploy tracking, and resource monitoring."
icon = "cloud"
draft = false
toc = true
weight = 6
tags = ["clusters", "kubernetes", "aspect", "deploy", "health"]
+++

The **Cluster Aspect** adds a Clusters view to the dashboard with lightweight Kubernetes health monitoring, helm release tracking, and deploy drift detection — contextual to the repos Arcanum manages.

{{< notice info >}}
The Cluster Aspect is **optional and disabled by default**: it is useless without a target cluster. While disabled, the Clusters destination is hidden from the dock, its route is not registered, and the Cluster Poll Interval setting is hidden. Enable it from **Codex → Aspects** (the power button next to `clusters`) or with `arc aspect enable clusters`. It ships with Arcanum, so it can be disabled again but not removed.
{{< /notice >}}

## Prerequisites

| Requirement | Needed for |
|-------------|------------|
| [`gol`](https://github.com/duplicateguid/golem) on `PATH` | Cluster switching, context status, chart versions, deploy drift |
| `gol plugin install semver` | `gol repo-version`, which resolves the version of each repo |
| `gol plugin install cluster` | Switching clusters and the context status |
| `kubectl` and `helm` | Health data, the release list and drift detection |

## Cluster Configuration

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

## Quick Look

The view is opened from the **Clusters** icon in the dock. A section rail switches between the four subtabs:

```
┌─ Clusters ── prod ───────────────────────────────┐
│  Overview  │  (subtab content)                   │
│  Deploys   │                                     │
│  Health    │                                     │
│  Output    │                                     │
└────────────┴─────────────────────────────────────┘
```

Cluster data is fetched when the view opens and held in memory while it stays open, so switching subtabs renders instantly. Data refreshes at the configured poll interval.

## Design Goals

- **Not a k8s dashboard** — no full resource CRUD, no namespace browser, no k9s replacement
- **Repo-contextual** — correlates pods and charts back to the repos Arcanum manages
- **Deploy-aware** — surfaces helm releases and version drift
- **Graceful degradation** — the cluster list and switcher work without kubectl
- **Light management** — view logs, describe, delete crashing pods — nothing more

## Subtabs

The view has four subtabs: [Overview](#overview), [Deploys](#deploys), [Health](#health), and Output (the output of cluster switching).

---

## Overview

At-a-glance cluster health, repo-to-chart mapping, and cluster switching.

### Hero Banner

Contextual severity banner at the top:

| State | When | Example text |
|-------|------|--------------|
| Healthy | No failed or pending pods, all nodes ready | `All systems healthy` |
| Warning | Pending pods or nodes not ready | `2 pods pending` |
| Critical | Failed pods | `3 pods failing, 1 node not ready` |

Critical and warning banners show `View in Health →` and switch to the Health subtab when clicked.

### Triptych Status Bar

Three compact metric cards below the hero:

| Card | Primary | Secondary | Visual |
|------|---------|-----------|--------|
| **Nodes** | `Ready/Total` | — | Fill bar: green if all ready, amber if degraded |
| **Pods** | Running count | Pending/Failed counts | Stacked bar (green/amber/red) |
| **Deploys** | Releases updated today (`—` if none) | `✗ N failed` or `✓ all ok` | |

### Your Apps

One card per tracked repository that has Helm charts. A card shows the repo name and chart count; clicking it lists each chart with its version. The section appears when cluster health data is available.

**Chart-to-repo correlation** is built by scanning `helm-charts/*/Chart.yaml` and `helm-charts/*/charts/*/Chart.yaml` in each tracked repo. A repo that renames `helm-charts` in its [`.golem.yaml`](https://github.com/duplicateguid/golem/blob/main/docs/content/docs/configuration/golem-yaml.md) (`dirs.helm-charts`) is scanned there instead.

```
▸ 📦 web-gateway                    1 chart

▾ 📦 data-pipeline                  3 charts
  ├── data-pipeline            v1.0.0
  ├── data-pipeline-monitor    v1.0.0
  └── data-pipeline-process    v1.0.0
```

#### Chart Scanning

The scanner handles two chart layouts:

| Layout | Example | Scan Path |
|--------|---------|-----------|
| **Flat** | `web-gateway/helm-charts/web-gateway/Chart.yaml` | `helm-charts/*/Chart.yaml` |
| **Parent + Sub-charts** | `data-pipeline/helm-charts/data-pipeline/charts/data-pipeline-monitor/Chart.yaml` | `helm-charts/*/charts/*/Chart.yaml` |

**Version resolution:** Chart versions are resolved by running `gol repo-version` from inside each repo directory (not from Chart.yaml). This returns the version computed from `version.yaml` by Golem's semver plugin. If the command fails, the scanner falls back to the `version` field in Chart.yaml.

### Active Cluster and Context Badge

The **Active Cluster** card shows the name, kube-context and registries of Golem's `active-cluster`. A badge next to the name reports whether that cluster and the kubectl current-context agree, as given by `gol cluster status --json`:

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

### Cluster Switcher

With more than one cluster configured, the bottom of the Overview subtab lists them all. Selecting one runs `gol cluster switch <name>` and streams it to the Output subtab. When it succeeds, the cluster list and context status reload; health and deploy data follow at the next poll.

---

## Deploys

Version drift followed by the list of Helm releases.

### Helm Releases

`gol deploy` runs helm under the hood, so deploys show up as helm revisions. The list comes from `helm list -A -o json` and shows up to 20 releases, each with its status mark, name, revision, app version, namespace and chart:

```
RECENT RELEASES
┌──────────────────────────────────────────────────┐
│ ✓ web-gateway      rev 47                   3.2.1│
│   default · web-gateway-3.2.1                    │
├──────────────────────────────────────────────────┤
│ ✗ data-pipeline    rev 12                   1.0.0│
│   default · data-pipeline-1.0.0                  │
└──────────────────────────────────────────────────┘
```

A release whose status is not `deployed` is marked ✗.

### Stale Deployments (Version Drift)

Compares each release's chart version (what IS deployed) with the version resolved from the repo that holds the chart (what SHOULD be deployed). Any difference is listed; the section is hidden when there is none.

```
⚠ STALE DEPLOYMENTS — 1 repo
┌──────────────────────────────────────────────┐
│ 📦 web-gateway                               │
│    deployed: 3.2.1 · repo: 3.3.0             │
└──────────────────────────────────────────────┘
```

---

## Health

Problem pods with inline actions, node resource pressure, and warning events.

### Layout

Two columns: problem pods, warning events and action output on the left, node resources on the right.

### Problem Pods

Pods NOT in `Running` + `Ready` state, grouped by severity:

| Severity | Statuses | Color |
|----------|----------|-------|
| 🔴 Critical | `CrashLoopBackOff`, `Error`, `OOMKilled` | `#f7768e` |
| 🟡 Warning | `Pending`, `ImagePullBackOff`, `ContainerCreating` | `#e0af68` |

Each pod entry shows its name, namespace, status reason, restart count and image.

**Quick actions:**
- **View Logs** — one-shot `kubectl logs --tail=100`
- **Describe** — `kubectl describe pod`
- **Delete Pod** — `kubectl delete pod` after you confirm (only for CrashLoop pods, forces reschedule)

Command output appears in an **Output** section below the warning events.

Empty state: "All pods healthy ✓" with green checkmark.

### Node Resource Bars

Per-node CPU and Memory as horizontal fill bars:

| Threshold | Color |
|-----------|-------|
| < 60% | Green `#9ece6a` |
| 60–85% | Amber `#e0af68` |
| > 85% | Red `#f7768e` |

⚠ icon appears on any bar at 80% or more. Node usage comes from `kubectl top nodes`, which needs metrics-server.

```
node-1   CPU ██████░░░░ 62%
         MEM ████████░░ 81%  ⚠
node-2   CPU ████░░░░░░ 38%
         MEM ██████░░░░ 58%
```

### Warning Events Feed

The last 15 Warning-type Kubernetes events. Events older than 1 hour collapse into an "N older events" toggle.

```
⚠ 2m   Pod billing-api OOMKilled
⚠ 8m   Node node-1 MemoryPressure
⚠ 1h   Pod data-worker FailedSchedule
       ▸ 7 older events
```

---

## Graceful Degradation

The view still lists and switches clusters without `kubectl` or `helm`:

| Condition | Behavior |
|-----------|----------|
| kubectl not found | The Overview, Deploys and Health subtabs show a banner |
| helm not found | No releases or drift are listed |
| A cluster data request fails | Health is shown as unavailable ("Failed to fetch") |
| `cluster` plugin not installed | Clusters are listed, an install hint is shown and switching is disabled |
| No golem `config.yaml`, or it cannot be parsed | `GET /api/golem/clusters` returns `500` and the view shows the error |
| No repos with charts | "Your Apps" is hidden and no drift is reported |

---

## Configuration

The cluster option in `~/.config/arcanum/config.yaml`:

```yaml
cluster_poll_interval: 300   # seconds, default 300 (5 min), 0 = disabled
```

It is also configurable from Settings with a slider (0–1800 seconds, step 60).

---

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

The bundled manifest also sets `entrypoint: inline` and `enabled: false`. It is used for metadata and discovery; rendering is built into the app in `views/ClustersView.tsx`.

---

## API Endpoints

The cluster list comes from [`GET /api/golem/clusters`]({{< relref "/docs/api-reference" >}}#list-golem-clusters). The data endpoints are under `/api/cluster/`; kubectl/helm endpoints use the active cluster's kubeContext (`--context {ctx}`).

| Endpoint | Method | Purpose | Data Source |
|----------|--------|---------|-------------|
| `/api/golem/clusters` | GET | Cluster list, active cluster and context status | golem `config.yaml` + `gol cluster status --json` |
| `/api/cluster/health` | GET | Aggregated node + pod summary | `kubectl get nodes -o json` + `kubectl get pods -A -o json` |
| `/api/cluster/pods/problems` | GET | Non-running/ready pods with detail | `kubectl get pods -A -o json` (filtered) |
| `/api/cluster/nodes/resources` | GET | Per-node CPU/Memory percentages | `kubectl top nodes --no-headers` |
| `/api/cluster/events` | GET | Warning-type events | `kubectl get events -A --field-selector type=Warning -o json` |
| `/api/cluster/charts` | GET | Chart-name → repo-name mapping | Filesystem scan of golem repos |
| `/api/cluster/helm/releases` | GET | Helm release list | `helm list -A -o json` |
| `/api/cluster/deploys/drift` | GET | Stale deploy detection | `gol repo-version` vs `helm list` chart version |

---

## Frontend Components

```
src/app/
├── views/ClustersView.tsx        # Route, subtab rail, centralized data cache, polling
└── components/cluster/
    ├── types.ts                  # Shared types, ClusterDataCache, EMPTY_CACHE, severity
    ├── ClusterOverview.tsx       # Hero + triptych + cluster details + your apps + switcher
    ├── ContextStatus.tsx         # Context badge, drift notice, missing-plugin hint
    ├── ClusterDeploys.tsx        # Stale deploys + helm releases
    ├── ClusterHealth.tsx         # Pods, events, node resources + pod actions
    └── ClusterWidgets.tsx        # Reusable components: HeroBanner, Triptych, YourApps,
                                  #   ProblemPodCard, NodeResourceBar, WarningEventsFeed,
                                  #   HelmTimeline, StaleDeploys, KubectlMissingBanner
```

---

## Data Flow

```
ClustersView mounts
  → GET /api/golem/clusters (not repeated by the poll)
  → Fetch ALL cluster data in parallel (centralized cache):
      GET /api/cluster/health
      GET /api/cluster/charts
      GET /api/cluster/helm/releases
      GET /api/cluster/deploys/drift
      GET /api/cluster/pods/problems
      GET /api/cluster/nodes/resources
      GET /api/cluster/events
  → Cache stored in view state as ClusterDataCache
  → Render active subtab from cached data

User switches subtab (e.g. Overview → Health)
  → Instant render from ClusterDataCache (no fetch, no loading skeleton)

Auto-refresh tick (every cluster_poll_interval, default 5 min)
  → Re-fetch all data silently in background
  → Update cache → subtabs re-render with fresh data

User clicks View Logs on a pod
  → POST /api/command/run with kubectl logs {pod} -n {ns} --tail=100
  → Stream into the Health subtab's Output section
```

---

## Design Tokens

Colors come from the active theme:

| Element | Token |
|---------|-------|
| Healthy / Running | `--arc-accent-green` |
| Warning / Pending | `--arc-accent-gold` |
| Error / Failed | `--arc-accent-red` |
| Info / Neutral | `--arc-accent-blue` |
| Kubernetes accent | `--arc-accent-cyan` |

---

## See Also

- [Aspects]({{< relref "aspects" >}}) — General aspect plugin documentation
- [Configuration]({{< relref "/docs/configuration" >}}) — Config file schema
- [API Reference]({{< relref "/docs/api-reference" >}}) — REST API documentation
- [Architecture]({{< relref "/docs/architecture" >}}) — System design overview
