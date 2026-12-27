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
| `run <name>` | `--repo <name\|path>`, `--yes` (`-y`) | Run it; `--repo` is required unless its scope is `all` |
| `add <name>` | `--run` (required), `--description`, `--scope` (`single` or `all`, default `single`), `--group`, `--output` (`silent` or `terminal`), `--condition`, `--confirm`, `--repos <glob>` | Add a cantrip to the config |
| `remove <name>` | | Remove a user cantrip (core cantrips cannot be removed) |

`--repo` takes a tracked repository's name or path, or the path of any other directory.

A cantrip marked `confirm` (such as `hard-reset` and `nuke-all`) lists the repositories it will run in and asks `Continue? [y/N]`. Any answer but `y` or `yes` cancels, as does a closed stdin, and the command exits non-zero. Pass `--yes` to skip the prompt in scripts.
