+++
title = "arc cantrip"
description = "Manage and run cantrips."
icon = "auto_fix_high"
draft = false
toc = true
weight = 310
tags = ["cli", "plugins", "cantrips"]
+++

## `arc cantrip`

Manages and runs [cantrips](../../plugins/cantrips/): short shell commands, either built in or defined in `config.yaml`.

| Subcommand | Flags | Description |
|------------|-------|-------------|
| `list` | | List built-in and user cantrips |
| `info <name>` | | Show a cantrip's definition |
| `run <name>` | `--repo <name\|path>`, `--yes` (`-y`) | Run a cantrip |
| `add <name>` | see below | Add a cantrip to the config |
| `remove <name>` | | Remove a user cantrip |

## Adding

| Flag | Default | Description |
|------|---------|-------------|
| `--run` | required | Shell command |
| `--description` | | Description |
| `--scope` | `single` | `single` or `all` |
| `--group` | | Group label in the dashboard |
| `--output` | `silent` | `silent` or `terminal` |
| `--condition` | | Command that must exit 0 for the cantrip to apply |
| `--confirm` | off | Ask before running, in the dashboard and on the command line |
| `--repos` | | Glob on repository names |

Names cannot contain spaces. Adding a cantrip with a built-in's name overrides it. Built-in names cannot be removed, including overridden ones.

## Running

`--repo` takes a tracked repository's name or path, or the path of any other directory; anything else is an error. It is required for `single` cantrips; an `all` cantrip without it runs on every tracked repository. Repositories that fail `--condition` or `--repos` are silently left out, and each run is limited to 60 seconds. `arc` exits zero even when the command fails.

A cantrip marked `confirm` (such as `hard-reset` and `nuke-all`) lists the target repositories and asks `Continue? [y/N]`. Any answer but `y` or `yes` cancels, as does a closed stdin, and the command exits non-zero. Pass `--yes` (`-y`) to skip the prompt in scripts.

> **Warning:** Built-ins such as `hard-reset` and `nuke-all` discard work.

## Example

```console
$ arc cantrip add last-commit --run 'git log -1 --format=%s' --scope all
Cantrip "last-commit" added.
$ arc cantrip run last-commit
✓ atlas-api — feat: add rate limiting
✓ billing-service — chore: initial commit
✓ docs-site — chore: initial commit
```

A failed run is reported like this:

```text
✗ docs-site (exit 3) — nope
```
