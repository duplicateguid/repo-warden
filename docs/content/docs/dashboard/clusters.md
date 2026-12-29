+++
title = "Clusters"
description = "Kubernetes health, releases and problem pods for your apps."
icon = "hub"
draft = false
toc = true
weight = 155
tags = ["dashboard", "clusters", "kubernetes"]
+++

Clusters shows the health of your golem cluster: what is deployed, what has drifted from the repository and which pods are in trouble.

It is off by default. Turn on the `clusters` aspect in the [Codex](../codex/), or run:

```bash
arc aspect enable clusters
```

It needs a golem cluster configuration, `gol`, `kubectl` and `helm`. See [Cluster aspect](../../plugins/cluster-aspect/) for setup.

![The Clusters view: the active cluster, its nodes and applications, and any problem pods](../../../screenshots/clusters.jpg)

The subtitle names the active cluster. A rail switches between four tabs. Data is read when you open the view and then every `cluster_poll_interval` seconds (300 by default; set it under [General](../settings/#general), where 0 turns polling off). A hidden tab reads nothing; it catches up when you return to it. If part of the data cannot be read, a line above the tab names it and the rest stays current.

## Overview

- A health banner and counts of nodes, pods and today's deployments. An unhealthy banner opens **Health**.
- The active cluster with its context badge: aligned, drifted or unknown. When the kube context has drifted, the current and expected contexts are shown with **Switch context**.
- Your applications, grouped by repository, with chart versions.
- With the Tarot style, also cards for each node with CPU and memory use, and tables of problem pods and warning events.

When there is more than one cluster, **Switch Cluster** runs `gol cluster switch` and shows it in the Output tab. It needs golem's cluster plugin; the page tells you how to install it if it is missing.

## Deploys

Applications whose deployed version differs from the repository's are listed as stale, followed by recent helm releases and their status.

## Health

Problem pods, node resource use and warning events. Each problem pod has:

| Button | What it runs |
|--------|--------------|
| View Logs | The last 100 log lines |
| Describe | `kubectl describe pod` |
| Delete Pod | `kubectl delete pod`. Shown only for pods in a crash loop |

**Delete Pod** asks you to confirm first.

The output of these commands appears below the lists.

## Output

The output of cluster switches made on this view.
