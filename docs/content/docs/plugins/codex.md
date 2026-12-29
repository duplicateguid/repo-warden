---
title: "Codex"
description: "Plugin registry and management UI."
icon: "menu_book"
draft: false
toc: true
weight: 7
tags: ["plugins", "registry", "dashboard", "codex", "management"]
keywords: ["codex", "plugin registry", "rune install", "aspect", "cantrip"]
---

The **Codex** is where you see which runes, aspects and cantrips you have, and turn them on and off. It has a dashboard view and an `arc codex` command.

## In the dashboard

Select the **Codex** icon in the dock (`/codex`). In the Tarot skin (the default) runes and aspects are cards beside the cantrips on one page. The Ledger skin has a section rail for **Runes**, **Aspects** and **Cantrips**.

- **Runes** show their version, source, description and subcommands. You can enable, disable and remove them. The bundled rune shows a lock instead.
- **Aspects** show their type, a `core` badge and their tabs. You can enable and disable them, apart from locked ones, and remove those that are not bundled.
- **Cantrips** can be searched by name, description, group or ecosystem and filtered to **All**, **Core** or **User**. **Add** opens a form (name, group, description, command, scope). User cantrips can be deleted; core ones cannot, and there is no editing in place.

The dashboard cannot install or update plugins. Use [`arc rune`](../runes/) and [`arc aspect`](../aspects/) for that.

## From the command line

```bash
arc codex list
arc codex search <query>
arc codex info <name>
```

- `arc codex list`: everything in the registry
- `arc codex search <query>`: by name, description or tags
- `arc codex info <name>`: one entry

The Codex is for discovery only. `arc rune install` and `arc aspect install` take a [source](../runes/#sources), not a Codex name.

## The registry

The registry is a YAML index, `codex.yaml`, built into the `arc` binary. It lists the bundled rune, aspects and cantrip groups. The command line can read the index from a GitHub repository instead:

```yaml
# ~/.config/arcanum/config.yaml
codex:
  source: org/repo   # reads codex.yaml from the repo's main branch
```

The dashboard always uses the built-in index.

### Index format

An excerpt:

```yaml
# codex.yaml
runes:
  - name: golem
    description: "Build, deploy, and validate repos with Golem"
    author: udit
    source: embedded
    tags: [build, deploy, validate, golem]

aspects:
  - name: clusters
    description: "Kubernetes cluster health, deploy tracking, and resource monitoring"
    author: udit
    source: embedded
    tags: [kubernetes, cluster, deploy, health, monitoring]
    type: dashboard-widget

cantrips:
  - name: quick-actions
    description: "Open repos, copy paths, and clipboard utilities"
    author: arcanum
    source: embedded
    tags: [clipboard, open, copy, quick]
```
