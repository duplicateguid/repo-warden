+++
title = "arc aspect"
description = "Manage aspect plugins."
icon = "palette"
draft = false
toc = true
weight = 300
+++

## `arc aspect`

Manage [aspect plugins](../../plugins/aspects/), which extend the dashboard.

| Subcommand | Flags | Description |
|------------|-------|-------------|
| `install <source>` | `--from-source <repo>`, `--branch`, `-f`, `--force` | Install an aspect |
| `list` | `--json` | List installed aspects |
| `info <name>` | | Show an aspect's details |
| `update [name]` | `--all` | Update one or all aspects |
| `enable <name>` / `disable <name>` | | Turn an aspect on or off |
| `remove <name>` | `--yes` | Remove an installed aspect (asks first unless `--yes`) |

A source is a local path, a GitHub `org/repo` shorthand, or an `https://`, `ssh://` or `user@host:path` git remote; other transports, including `http://` and `git://`, are not cloned.
