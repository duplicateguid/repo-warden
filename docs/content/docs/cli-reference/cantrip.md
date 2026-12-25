+++
title = "arc cantrip"
description = "Manage and run cantrips."
icon = "auto_fix_high"
draft = false
toc = true
weight = 310
+++

## `arc cantrip`

Manage and run [cantrips](../../plugins/cantrips/), lightweight shell commands defined in `config.yaml`.

| Subcommand | Flags | Description |
|------------|-------|-------------|
| `list` | | List all cantrips |
| `info <name>` | | Show a cantrip's definition |
| `run <name>` | `--repo <path>` | Run it; `--repo` is required unless its scope is `all` |
| `add <name>` | `--run` (required), `--description`, `--scope` (`single` or `all`, default `single`), `--group`, `--output` (`silent` or `terminal`), `--condition`, `--confirm`, `--repos <glob>` | Add a cantrip to the config |
| `remove <name>` | | Remove a user cantrip (core cantrips cannot be removed) |
