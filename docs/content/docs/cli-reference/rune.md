+++
title = "arc rune"
description = "Manage rune plugins."
icon = "bolt"
draft = false
toc = true
weight = 290
+++

## `arc rune`

Manage [rune plugins](../../plugins/runes/), which add their own commands to `arc`.

| Subcommand | Flags | Description |
|------------|-------|-------------|
| `install <source>` | `--from-source <repo>`, `--branch`, `--force` | Install from a local path, GitHub release or git repository |
| `list` | `--json` | List installed runes |
| `info <name>` | | Show a rune's details |
| `update [name]` | | Update one or all runes |
| `enable <name>` / `disable <name>` | | Turn a rune on or off |
| `remove <name>` | `--yes` | Remove a rune |

A source is a local path, a GitHub `org/repo` shorthand, or an `https://`, `ssh://` or `user@host:path` git remote; other transports, including `http://` and `git://`, are not cloned.
