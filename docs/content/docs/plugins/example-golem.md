---
title: "Example: Golem"
description: "How Golem is integrated as a Rune, Cantrips, and a dashboard tab."
icon: "school"
draft: false
toc: true
weight: 7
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

{{% alert context="success" %}}
**Implemented** — Golem ships as a bundled rune, a group of core cantrips, and a built-in **Golem** tab on the repo page.
{{% /alert %}}

This walkthrough uses [Golem](https://github.com/duplicateguid/golem) — a Go-based build orchestrator for container-based CI/CD pipelines. Golem is also Cobra-based, making it a natural fit as an Arcanum rune.

## Rune — `arc golem`

### What Gets Exposed

The bundled rune declares these subcommands. Everything else (`config`, `plugin`, `update` and so on) stays in the standalone `gol` CLI.

| Subcommand | Runs |
|------------|------|
| `build` | `gol build` |
| `deploy` | `gol deploy` |
| `validate` | `gol validate` |
| `repo-version` | `gol repo-version` (needs `gol plugin install semver`) |

### Manifest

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

### Usage

The daemon installs the rune when it starts. After that:

```bash
# Use as first-class commands, from inside the repo
cd ~/Git/arcanum
arc golem build images
arc golem build go arcanum
arc golem deploy --cluster staging
arc golem validate
```

## Cantrip — Quick Actions

### Definitions

Arcanum's core cantrips already include a `Golem` group. All four have `scope: single`, `output: terminal` and `ecosystem: golem`:

| Cantrip | Label in the palette | Runs |
|---------|----------------------|------|
| `golem-build` | Build with Golem | `gol build go` |
| `golem-build-images` | Build container images | `gol build images` |
| `golem-validate` | Validate repo | `gol validate` |
| `golem-version` | Show version | `gol repo-version` |

See [Cantrips]({{< ref "cantrips" >}}) for overriding them in `config.yaml`.

### Dashboard Experience

On the card of a repo with the `golem` ecosystem tag (a Taskfile containing `Required by golem`), the cantrip palette lists the group:

```
┌──────────────────────────────────┐
│  Golem                           │
│    Build with Golem              │
│    Build container images        │
│    Validate repo                 │
│    Show version                  │
└──────────────────────────────────┘
```

Each runs in the repo's Terminal tab. On other repos the group is held back.

## Golem Tab

A repo with a `version.yaml` gets a **Golem** tab on its page. It is built into the app, not installed as an aspect. It streams each command's output below the buttons:

| Group | Buttons |
|-------|---------|
| **Build** | Build All, Images, Charts, Projects |
| **Deploy** | Deploy All, Images, Charts, with a cluster selector |
| **Validate** | Validate All, Charts, Security |

**Skip Validation** adds `--skip-validation` to build and deploy commands. The selected cluster is passed to deploy commands as `--cluster <name>`.

The Overview tab of the same repo shows **Golem stats**, from the runs and security scans Golem has saved on this machine. Arcanum asks `gol stats --json` for them, and summarises the saved runs itself when Golem's `stats` plugin is missing or too old.

With the plugin's answer the panel also shows:

- **Security**: what the latest scans found, how that changed over scans, the oldest finding, the most vulnerable targets and packages, and how fresh and complete the scans are. Scans that keep only counts leave out what needs single findings.
- **Reliability and time**: flaky work, time lost, recovery, stopped runs, the trend against the period before, deploys, runs by hour and weekday, and the time by step and by `gol` version.
Without it the panel shows the run totals, the recent runs and the slowest and failing steps.

Either way the panel ends with how many achievements are earned and a **See all** link to the repository's **Achievements** tab, opened on the same period. The count, the link, the tab and the **Achievements** destination are there while the `achievements` [aspect]({{< ref "aspects" >}}) is on, as it is by default. The destination lists every achievement as a row with its badge, what it takes, the tier it reached and the progress to the next, grouped into runs, security and other. Without the plugin's answer it lists the three achievements Arcanum works out itself, each with a star. You can change the repository and the period there (7 days, 30 days or all time).

Below that line, **Recent achievements** shows up to three earned achievements, newest first, each with its badge, name, tier and how long ago it was earned (hover for the exact date and time). The dates come from the `stats` plugin, so they need `golem-stats` 1.4.0 or later; with an older plugin, or without one, or when nothing earned has a date, the block is not shown.

The repo page also has an **Achievements** tab, after **Security**, with the same list for that repository and the same choice of period. It too needs the `achievements` aspect.

## End-to-End Workflow

```bash
# 1. Start the dashboard (this also installs the golem rune)
arc daemon foreground

# 2. From the dashboard:
#    - Press Ctrl+K on the arcanum card → "Build container images"
#    - Open the arcanum repo → Golem tab → Validate All

# 3. From the CLI:
arc cantrip run golem-build-images --repo ~/Git/arcanum
```
