---
title: "Example: Golem"
description: "How Golem is integrated as a Rune, Cantrips, and a dashboard tab."
icon: "school"
draft: false
toc: true
weight: 8
tags:
  - plugins
  - example
  - golem
  - runes
  - cantrips
keywords:
  - golem
  - plugin tiers
  - build orchestrator
---

[Golem](https://github.com/duplicateguid/golem) is a build orchestrator for container-based CI/CD pipelines. Arcanum supports it in three ways, which together show what plugins can do: the `arc golem` rune, a group of core cantrips, and a **Golem** tab on the repository page.

## Using it

Install `gol` so that it is on your `PATH`, then start the daemon (`arc daemon start`, or `arc daemon foreground`). Everything else ships with Arcanum.

```bash
cd ~/Git/arcanum
arc golem build images
arc golem deploy --cluster staging
arc golem validate
arc golem repo-version

arc cantrip run golem-build-images --repo ~/Git/arcanum
```

`arc golem repo-version` needs the semver plugin: `gol plugin install semver`.

In the dashboard, press `Ctrl+K` on a golem repository's card and pick a **Golem** cantrip, or open the repository and use its **Golem** tab.

## The Golem tab

A repo with a `version.yaml` gets a **Golem** tab on its page. It is built into the app, not installed as an aspect. It streams each command's output below the buttons:

| Group | Buttons |
|-------|---------|
| **Build** | Build All, Images, Charts, Projects |
| **Deploy** | Deploy All, Images, Charts, with a cluster selector |
| **Validate** | Validate All, Charts, Security |

**Skip Validation** adds `--skip-validation` to build and deploy commands. The selected cluster is passed to deploy commands as `--cluster <name>`.

## Golem stats and achievements

The **Overview** tab of a golem repository shows **Golem stats** from the runs and security scans Golem has saved on this machine, for the last 7 days, 30 days or all time. With Golem's `stats` plugin it covers security findings, flaky and slow work, deploys and timing. Without the plugin, or with one that is too old, it shows run totals, recent runs and the slowest and failing steps.

With the `achievements` [aspect](../aspects/) on (the default), the panel ends with the number of achievements earned and a **See all** link to the repository's **Achievements** tab. The **Achievements** dock destination shows the same for any golem repository. **Recent achievements** and the earned dates need `golem-stats` 1.4.0 or later. Without the plugin there are only the three achievements Arcanum works out itself. See the [achievements guide](../../dashboard/achievements/).

## The Golem cantrips

Arcanum's core cantrips already include a `Golem` group. All four have `scope: single`, `output: terminal` and `ecosystem: golem`:

| Cantrip | Label in the palette | Runs |
|---------|----------------------|------|
| `golem-build` | Build with Golem | `gol build go` |
| `golem-build-images` | Build container images | `gol build images` |
| `golem-validate` | Validate repo | `gol validate` |
| `golem-version` | Show version | `gol repo-version` |

They are offered only for repositories with the `golem` ecosystem tag (a Taskfile containing `Required by golem`), and run in the repository's Terminal tab. See [Cantrips](../cantrips/) for overriding them.

## The `arc golem` rune

The bundled rune declares these subcommands. Everything else (`config`, `plugin`, `update` and so on) stays in the standalone `gol` CLI.

| Subcommand | Runs |
|------------|------|
| `build` | `gol build` |
| `deploy` | `gol deploy` |
| `validate` | `gol validate` |
| `repo-version` | `gol repo-version` (needs `gol plugin install semver`) |

### Manifest

Use it as a model for your own [rune](../runes/#writing-a-rune).

```yaml
# ~/.config/arcanum/runes/golem/rune.yaml
apiVersion: arcanum.dev/v1
name: golem
version: 0.2.0
shortDescription: "Build, deploy, and validate repos with Golem"
longDescription: |
  Exposes Golem repo-specific commands through Arcanum, allowing you to
  build, deploy, validate, and inspect any tracked repository managed by
  the Golem build framework. Requires the gol command on your PATH.
author: udit
homepage: https://github.com/duplicateguid/repo-warden
command: ./bin/golem
examples:
  - "arc golem build images"
  - "arc golem deploy --cluster staging"
  - "arc golem validate"
  - "arc golem repo-version"
subcommands:
  - name: build
    description: "Build projects, container images, or Helm charts"
  - name: deploy
    description: "Build, push, and install to a target cluster"
  - name: validate
    description: "Validate Helm charts or run security checks"
  - name: repo-version
    description: "Compute and display the project version"
source:
  type: local
```

The `golem` rune bundled with Arcanum does not build `gol` from source. `bin/golem` is a wrapper script that runs the `gol` on your `PATH`, or prints a not-found message, so install Golem first.
