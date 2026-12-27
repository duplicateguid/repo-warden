+++
title = "arc rune"
description = "Manage rune plugins."
icon = "bolt"
draft = false
toc = true
weight = 290
tags = ["cli", "plugins", "runes"]
+++

## `arc rune`

Manages [rune plugins](../../plugins/runes/), which add their own commands to `arc`.

| Subcommand | Flags | Description |
|------------|-------|-------------|
| `install <source>` | `--from-source <repo>`, `--branch <ref>` (default `main`), `--force` | Install a rune |
| `list` | `--json` | List installed runes |
| `info <name>` | | Show a rune's details |
| `update [name]` | | Update one rune, or all of them |
| `enable <name>` | | Turn a rune on |
| `disable <name>` | | Turn a rune off without removing it |
| `remove <name>` | `--yes` | Remove a rune (asks first unless `--yes`) |

## Sources

- A local directory, such as `./my-rune`.
- A GitHub shorthand, `org/repo` or `org/repo@v1.2.0`. A release asset for your platform is used if there is one, otherwise the repository is cloned.
- A git URL: `https://`, `ssh://` or `user@host:path`. `http://` and `git://` are refused.
- With `--from-source <repo>`, the argument is a rune name, installed from `projects/<name>/` in that repository.

Installing over an existing rune needs `--force`.

## Example

```console
$ arc rune install ./hello
✓ Rune "hello" (v1.0.0) installed successfully
$ arc rune list
NAME    COMMAND   VERSION   STATUS    DESCRIPTION                           SOURCE
hello   hello     1.0.0     enabled   Say hello to the current repository   (local)
$ arc hello
hello from /home/dev/Git/atlas-api
$ arc rune update
✓ hello: already up-to-date (v1.0.0)
$ arc rune remove hello --yes
✓ Rune "hello" removed
```
