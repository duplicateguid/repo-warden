+++
title = "arc codex"
description = "Browse the plugin registry."
icon = "menu_book"
draft = false
toc = true
weight = 320
tags = ["cli", "plugins", "codex"]
+++

## `arc codex`

Browses the [plugin registry](../../plugins/codex/). It only reads; install a plugin with [`arc rune install`](../rune/) or [`arc aspect install`](../aspect/).

| Subcommand | Description |
|------------|-------------|
| `list` | List every entry, with type, author and tags |
| `search <query>` | Match names, descriptions and tags, ignoring case |
| `info <name>` | Show one entry |

The registry is built into `arc` unless [`codex.source`](../../configuration/cantrips-and-codex/) points at another one. A source of `embedded` means the plugin ships with Arcanum.

{{< cli "codex" >}}
