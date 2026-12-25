---
title: "Codex"
description: "Plugin registry and management UI."
icon: "menu_book"
draft: false
toc: true
weight: 5
tags: ["plugins", "registry", "dashboard", "codex", "management"]
keywords: ["codex", "plugin registry", "rune install", "aspect", "cantrip"]
---

{{% alert context="success" %}}
**Implemented** — The `arc codex` commands, the dashboard view and the embedded registry all work.
{{% /alert %}}

The **Codex** is Arcanum's plugin registry and management interface. It has two components:

1. **CLI commands** (`arc codex`) — search and browse available plugins
2. **Dashboard UI** — a view for seeing plugins, enabling or disabling them, and adding cantrips

## Codex Registry

The registry is a YAML index, `codex.yaml`, embedded in the Arcanum binary. It lists the bundled runes, aspects and cantrip groups.

### Index Format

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

### CLI Reference

```bash
arc codex search <query>          # Search by name, description, or tags
arc codex list                    # List all available plugins
arc codex info <name>             # Show details for a plugin
```

The Codex is for discovery only. `arc rune install` and `arc aspect install` take a [source]({{< ref "runes" >}}), not a Codex name.

### Configuration

The CLI can read the index from a GitHub repository instead of the embedded copy. Set it in `~/.config/arcanum/config.yaml`:

```yaml
codex:
  source: org/repo   # reads codex.yaml from the repo's main branch
```

The dashboard always uses the embedded index.

## Dashboard Management UI

The Codex is a top-level **destination** reached from the **Codex icon** in the
floating dock (route `/codex`). A section rail switches between three tabs:

```
┌─ Codex ──────────────────────────────────────────────────────────────┐
│  Runes     │  ...                                                    │
│  Aspects   │                                                         │
│  Cantrips  │                                                         │
└────────────┴─────────────────────────────────────────────────────────┘
```

There is no install or update action in the dashboard; use the CLI for those.

### Runes Tab

Lists runes as cards. Each card shows:

- Name, version and source type
- Short description and author
- Declared subcommands
- Actions: enable/disable and remove. A locked (bundled) rune shows a lock instead

### Aspects Tab

The same card layout with aspect-specific fields:
- Type badge (for example `dashboard-widget` or `full-page`) and a `core` badge
- Contributed tab labels
- Enable/disable (a lock for locked aspects), and remove for aspects that are not bundled

### Cantrips Tab

A list of cantrips grouped by their `group` field:

- **Search** by name, description, group or ecosystem
- **All / Core / User** filter with counts
- Each entry shows its scope, ecosystem, description and command
- **Add** opens a form (name, group, description, command, scope)
- User cantrips can be deleted; core cantrips carry a shield badge and cannot. There is no in-place editing

### Visual Language

| Element | Icon | Color Accent |
|---------|------|-------------|
| Codex dock icon | `BookOpen` | — |
| Runes section | `Package` | Cyan |
| Aspects section | `Palette` | Purple |
| Cantrips section | `Zap` | Cyan |

### Empty States

- **No runes:** "No runes installed yet."
- **No aspects:** "No aspects installed yet."
- **No cantrips:** "No cantrips found."
