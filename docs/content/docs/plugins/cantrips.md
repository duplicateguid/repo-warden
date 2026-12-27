---
title: "Cantrips"
description: "Lightweight scripts and quick actions."
icon: "auto_fix_high"
draft: false
toc: true
weight: 3
tags:
  - plugins
  - cantrips
  - automation
keywords:
  - cantrips
  - scripts
---

A **Cantrip** is a lightweight script or shell command — the simplest form of plugin. Arcanum ships with **core cantrips** that provide immediate value out of the box, and you can define your own in `config.yaml`.

## Core Cantrips

Arcanum includes 20 built-in cantrips:

| Group | Cantrips | Notes |
|-------|----------|-------|
| **Quick Actions** | `open-remote`, `open-in-editor`, `open-in-files`, `copy-branch`, `copy-clone-url`, `copy-last-sha` | |
| **Git Cleanup** | `prune-stale` (delete merged and gone branches), `gc` | |
| **Dangerous** | `hard-reset`, `nuke-untracked`, `nuke-all` | Ask for confirmation |
| **Fleet** | `fleet-dirty`, `fleet-unpushed`, `fleet-stale`, `fleet-prune-stale`, `fleet-find-todos` | `scope: all` |
| **Golem** | `golem-build` (`gol build go`), `golem-build-images` (`gol build images`), `golem-validate` (`gol validate`), `golem-version` (`gol repo-version`) | Only for `golem` repos |

`golem-version` needs Golem's semver plugin (`gol plugin install semver`).

Core cantrips cannot be removed, but you can **override** any core cantrip by defining a user cantrip with the same name.

## Trigger Modes

A cantrip runs when you pick it in the palette or run it with `arc cantrip run`. Its `trigger` is `manual` by default. A cantrip with any other value is left out of the palette, and nothing runs it automatically.

## Ecosystem Detection

Arcanum detects what kind of project each repo is by checking for marker files, in the repo root and up to three directory levels below it:

| Marker File(s) | Ecosystem Tag |
|---|---|
| `go.mod` | `go` |
| `package.json` | `node` |
| `Cargo.toml` | `rust` |
| `pyproject.toml`, `requirements.txt`, `setup.py` | `python` |
| `Dockerfile`, `docker-compose.yml`, `compose.yaml` | `docker` |
| `Chart.yaml` | `helm` |
| `Makefile` | `make` |
| `Taskfile.yml`, `taskfile.yml` (also `.yaml` and `.dist` variants) | `task` |
| `Gemfile` | `ruby` |
| `.terraform/`, `main.tf` | `terraform` |
| Taskfile containing `"Required by golem"` | `golem` |

The daemon detects ecosystems in the background after a scan, sync or refresh and persists them in config. The cantrip palette uses these tags to show or hide ecosystem-specific cantrips without forking a shell.

## Config Schema

Repos in config now support rich metadata including ecosystem tags:

```yaml
repos:
  - path: /home/user/project-a
    ecosystems:
      - go
      - docker
      - golem
  - path: /home/user/project-b
    ecosystems:
      - node
```

The old flat format (`repos: ["/path/a", "/path/b"]`) is auto-migrated on first load.

## CLI Reference

```bash
arc cantrip list                  # List all cantrips (core + user)
arc cantrip run <name> [--repo <name|path>] [--yes]  # Execute a cantrip; scope: single needs --repo
arc cantrip add <name> --run <cmd>      # Register a new cantrip
arc cantrip remove <name>         # Remove a user cantrip
arc cantrip info <name>           # Show cantrip details
```

`run` asks before running a cantrip marked `confirm`; `--yes` skips the question.

`add` also takes `--description`, `--scope` (default `single`), `--group`, `--output` (default `silent`), `--condition`, `--confirm` and `--repos`. A command is stopped after 60 seconds.

The `list` command shows a `SOURCE` column (`core` or `user`) to distinguish built-in from custom cantrips.

## User Cantrip Definition

Define custom cantrips in `~/.config/arcanum/config.yaml`:

```yaml
cantrips:
  lint-all:
    description: "Run linters across all tracked repos"
    run: "cd {repo} && make lint"
    scope: all
    group: General
    output: terminal
    condition: "test -f Makefile"

  copy-path:
    description: "Copy repo path to clipboard"
    run: "echo -n {repo} | {clipboard}"
    scope: single
    group: General
    output: silent
```

### Fields

| Field | Required | Default | Description |
|-------|----------|---------|-------------|
| `description` | Yes | — | Human-readable summary |
| `run` | Yes | — | Shell command to execute |
| `scope` | No | `single` | `single` (one repo) or `all` (every tracked repo) |
| `group` | No | — | Grouping label in the palette |
| `output` | No | `silent` | `terminal` (runs in the repo's terminal tab) or `silent` (toast only) |
| `trigger` | No | `manual` | Anything other than `manual` is never listed in the palette |
| `ecosystem` | No | — | Only show for repos with this ecosystem tag |
| `condition` | No | — | Shell check; the cantrip is only listed when this succeeds |
| `reason` | No | — | Shown in the palette when `condition` fails, for example `No remote configured` |
| `confirm` | No | `false` | Require confirmation before running |
| `detach` | No | `false` | Start the command and return at once, without waiting for it to exit. For commands that stay open, such as an editor |
| `repos` | No | — | Glob filter for repo names |

### Template Variables

| Variable | Description |
|----------|-------------|
| `{repo}` | Absolute path to the repository |
| `{repo.name}` | Repository directory name |
| `{repo.branch}` | Current branch, empty on a detached HEAD |
| `{clipboard}` | Platform-appropriate clipboard command (`pbcopy`, `wl-copy`, `xclip`, etc.) |
| `{open}` | Platform-appropriate open command (`xdg-open`, `open`, etc.) |

The repository values are shell-quoted for you, so write these placeholders outside your own quotes. This applies to both `run` and `condition`:

```bash
# Right
echo "== "{repo.name}" =="
cat {repo}/README.md

# Refused: the quotes around the value would no longer protect it
echo "== {repo.name} =="
sh -c 'cd {repo}'
```

A `{repo}`, `{repo.name}` or `{repo.branch}` placeholder is rejected when it is inside single or double quotes, backticks or `${…}`, when it follows a here-document (`<<`), or when it comes directly after a backslash. The check runs when the cantrip is added (`arc cantrip add`, or the API, which answers `400`) and again when it is run, so a definition edited by hand in `config.yaml` is refused too.

A cantrip that uses one of these placeholders does not run on a repository when a value it needs contains a control character or line separator: the path for any of the three, and also the branch name for `{repo.branch}`.

A `terminal` cantrip launched from the palette is typed into your shell. Only `{repo}`, `{repo.name}` and `{repo.branch}` are expanded, and nothing is typed if any line of the expanded command is 4096 bytes or longer.

## Dashboard Integration

### Cantrip Palette (Ctrl+K)

`Ctrl+K` (or `Cmd+K`) opens the cantrip palette from any page. It is a searchable list of the `trigger: manual` cantrips grouped by category; the arrow keys move through the list and `Enter` runs the highlighted cantrip.

A chip beside the search box shows the **target**, which decides what the list holds:

| Target | Lists | Runs through |
|--------|-------|--------------|
| **All repositories** | The `scope: all` (fleet) cantrips | The fleet terminal pane, as `arc cantrip run <name>` |
| One repository | That repository's runnable cantrips, plus **Delete Repository** | The repository's terminal tab, or silently for `output: silent` |

The palette starts on the repository whose card holds keyboard focus, else the card under the pointer, else the repository whose detail page is open. Otherwise it starts on **All repositories**. Press `Tab` or click the chip to pick a different target: type to filter repositories by name, `Enter` to choose, `Tab` or `Esc` to go back. The cantrip button on a repo card (⋮, or a wand on Tarot cards) opens the same palette already pointed at that repository, and the **Fleet** button on the Repositories page still lists the fleet cantrips.

With a repository as the target, the palette lists only cantrips that can run on it. A cantrip is left out when the repo lacks its ecosystem tag or when its `condition` fails. The footer says how many are held back, and **Show why** lists each one with its reason. Searching for a held-back cantrip by name shows the reason instead of an empty list. Held-back cantrips are never clickable.

```
┌──────────────────────────────────┐
│ [repo ▾]  Run a cantrip          │
│  Quick Actions                   │
│    Open repo on GitHub in browser│
│    Copy current branch name ...  │
│  Git Cleanup                     │
│    Delete branches that ...      │
│  Golem                           │  ← only for golem repos
│    Build with Golem              │
│  Dangerous                       │
│    Reset to match remote HEAD    │
│ Tab change target   ↵ run        │
└──────────────────────────────────┘
```

## Cantrip–Rune Spectrum

Cantrips and Runes exist on a complexity spectrum:

```
Inline cantrip (config.yaml)  →  Cantrip in a git repo  →  Full Rune
         lightweight                  shareable                full-featured
```

A cantrip that outgrows its one-liner definition can be promoted to a Rune.

## Codex Discovery

Core cantrips are registered in the **Codex** — Arcanum's embedded plugin registry. You can browse them from both the CLI and the dashboard:

### CLI

```bash
arc codex list              # Lists all runes, aspects, and cantrip groups
arc codex search go         # Search by name, description, or tag
arc codex info quick-actions  # Show details for a codex entry
```

### Dashboard (Codex View)

Open the Codex from the dock. The **Cantrips** tab shows all core and user cantrips with:

- **Search** — filter by name, description, group, or ecosystem
- **Filter** — toggle between All, Core, and User cantrips
- **Core badge** — core cantrips display a shield badge and cannot be deleted
- **Ecosystem tags** — green badges show which ecosystem a cantrip targets
- **Add** — create custom user cantrips from the same panel

Core cantrip definitions live in `plugins/cantrips/*.yaml`, mirrored in `projects/arcanum/internal/codex/registry/cantrips/`, which is embedded into the binary at build time.
