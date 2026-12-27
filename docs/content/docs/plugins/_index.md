+++
title = "Plugin System"
description = "Extend Arcanum with Runes, Cantrips, and Aspects."
icon = "extension"
draft = false
toc = true
weight = 460
+++

Arcanum's plugin system lets you extend the CLI and dashboard with three tiers of plugins, each named after concepts from the arcane tradition:

| Tier | Name | Purpose | Complexity |
|------|------|---------|------------|
| **Cantrip** | Quick scripts & actions | Lightweight shell commands and automations | One-liner to small script |
| **Rune** | CLI commands & backend extensions | Full Cobra subcommands with flags, help, and subcommands | Standalone executable + manifest |
| **Aspect** | Dashboard views | Turning dashboard views on and off; user-installed aspects do not render in the dashboard | Manifest (`aspect.yaml`) |

The architecture is modeled after the proven plugin system in [Golem](https://github.com/duplicateguid/golem), with extensions for the web dashboard.

## Quick Overview

```bash
# Cantrips — lightweight scripts
arc cantrip add lint-all --run "make lint"
arc cantrip run lint-all --repo ~/Git/my-repo

# Runes — full CLI plugins
arc rune list
arc golem build images          # a rune becomes a first-class command

# Aspects — dashboard plugins
arc aspect list
arc aspect enable clusters      # shows the Clusters view in the dashboard

# Codex — plugin registry
arc codex search golem
```

## Sections

| Page | Description |
|------|-------------|
| [Architecture]({{< ref "architecture" >}}) | Plugin discovery, execution, manifests, and filesystem layout |
| [Runes]({{< ref "runes" >}}) | CLI plugin system — manifests, installation, commands |
| [Cantrips]({{< ref "cantrips" >}}) | Lightweight scripts and quick actions |
| [Aspects]({{< ref "aspects" >}}) | Dashboard widgets, detail panes, and visual plugins |
| [Familiars]({{< ref "familiars" >}}) | Live agent sessions, worktree states and the Summons |
| [Codex]({{< ref "codex" >}}) | Plugin registry and management UI |
| [API Reference]({{< ref "api" >}}) | REST endpoints for plugin management |
| [Example: Golem]({{< ref "example-golem" >}}) | How Golem is integrated as a rune, cantrips, and a dashboard tab |
