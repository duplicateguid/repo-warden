+++
title = "arc aspect"
description = "Manage aspect plugins."
icon = "palette"
draft = false
toc = true
weight = 300
tags = ["cli", "plugins", "aspects"]
+++

## `arc aspect`

Manages [aspect plugins](../../plugins/aspects/), which extend the dashboard.

| Subcommand | Flags | Description |
|------------|-------|-------------|
| `install <source>` | `--from-source <repo>`, `--branch <ref>` (default `main`), `-f`, `--force` | Install an aspect |
| `list` | `--json` | List installed aspects |
| `info <name>` | | Show an aspect's details |
| `update [name]` | `--all` | Update one aspect, or all with `--all` |
| `enable <name>` | | Turn an aspect on |
| `disable <name>` | | Turn an aspect off without removing it |
| `remove <name>` | `--yes` | Remove an aspect (asks first unless `--yes`) |

A source takes the same forms as for [runes](../rune/#sources). `update` needs a name or `--all`.

## Example

{{< cli "aspect" >}}
