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

A **Cantrip** is a shell command you can run on one repository or on all of them. Arcanum ships 20, and you can add your own.

## Running a cantrip

In the dashboard press `Ctrl+K` (`Cmd+K` on macOS), pick a cantrip and press `Enter`. From a terminal:

```bash
arc cantrip list
arc cantrip info <name>
arc cantrip run fleet-dirty
arc cantrip run gc --repo ~/Git/my-repo
```

- `arc cantrip list`: every cantrip, core and user
- `arc cantrip info <name>`: what it runs
- `arc cantrip run fleet-dirty`: a fleet cantrip, on every tracked repo
- `arc cantrip run gc --repo ~/Git/my-repo`: a single-repo cantrip needs `--repo`

`--repo` takes a tracked repository's name or path, or another directory. `run` asks before running a cantrip marked `confirm`; `--yes` (`-y`) skips the question.

Where [background jobs](../../dashboard/jobs/) are available, a cantrip that the daemon runs (a silent one from the palette, or one run through the API) is a job: one for each repository. It goes on when the daemon stops or restarts, its output is kept, and it is stopped after an hour. A repository has at most 3 cantrip jobs waiting or running; a further run is refused.

Otherwise a command is stopped after 60 seconds, unless it is detached, and one that the daemon runs is also stopped, with all that it started, when the daemon stops or restarts. With `arc cantrip run`, Ctrl-C reaches the command as it does in a shell, so a `trap` in it can clean up, and no further repository is started.

A process that a command leaves running in the background is not waited for. If it still writes to the command's output 2 seconds after the command has ended, it is ended by `SIGPIPE`: redirect its output (`my-server >server.log 2>&1 &`) or set [`detach`](#fields).

## Adding your own

```bash
arc cantrip add lint --run "make lint" --output terminal
arc cantrip remove lint
```

`add` also takes `--description`, `--scope` (`single`, the default, or `all`), `--group`, `--output` (`silent`, the default, or `terminal`), `--condition`, `--confirm` and `--repos`. The **Cantrips** section of the [Codex](../codex/) adds and removes them too. To set any other field, edit [`config.yaml`](#defining-cantrips-in-configyaml).

## The cantrip palette

The palette opens from any page. It is a searchable list of the `trigger: manual` cantrips grouped by category; the arrow keys move through the list and `Enter` runs the highlighted cantrip.

A chip beside the search box shows the **target**, which decides what the list holds:

| Target | Lists | Runs through |
|--------|-------|--------------|
| **All repositories** | The `scope: all` (fleet) cantrips | The fleet terminal pane, as `arc cantrip run <name>` (with `--yes` for one you have already confirmed) |
| One repository | That repository's runnable cantrips, plus **Delete Repository** | The repository's terminal tab, or silently for `output: silent` |

The palette starts on the repository whose card holds keyboard focus, else the card under the pointer, else the repository whose detail page is open. Otherwise it starts on **All repositories**. Press `Tab` or click the chip to pick a different target: type to filter repositories by name, `Enter` to choose, `Tab` or `Esc` to go back. The cantrip button on a repo card (⋮, or a wand on Tarot cards) opens the same palette already pointed at that repository, and the **Fleet** button on the Repositories page still lists the fleet cantrips.

With a repository as the target, the palette lists only cantrips that can run on it. A cantrip is left out when the repo lacks its ecosystem tag or when its `condition` fails. The footer says how many are held back, and **Show why** lists each one with its reason. Searching for a held-back cantrip by name shows the reason instead of an empty list. Held-back cantrips are never clickable.

## Core cantrips

| Group | Cantrips | Notes |
|-------|----------|-------|
| **Quick Actions** | `open-remote`, `open-in-editor`, `open-in-files`, `copy-branch`, `copy-clone-url`, `copy-last-sha` | |
| **Git Cleanup** | `prune-stale` (delete merged and gone branches), `gc` | |
| **Dangerous** | `hard-reset`, `nuke-untracked`, `nuke-all` | Ask for confirmation |
| **Fleet** | `fleet-dirty`, `fleet-unpushed`, `fleet-stale`, `fleet-prune-stale`, `fleet-find-todos` | `scope: all` |
| **Golem** | `golem-build` (`gol build go`), `golem-build-images` (`gol build images`), `golem-validate` (`gol validate`), `golem-version` (`gol repo-version`) | Only for `golem` repos |

`golem-version` needs Golem's semver plugin (`gol plugin install semver`).

Core cantrips cannot be removed, but you can **override** any core cantrip by defining a user cantrip with the same name.

## Defining cantrips in config.yaml

Cantrips live under `cantrips` in `~/.config/arcanum/config.yaml`:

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
| `detach` | No | `false` | Start the command and return at once, without waiting for it to exit. For commands that stay open, such as an editor. A command that uses `{open}` needs it: on some desktops `xdg-open` runs the program it opens in the foreground, where a time limit would end it |
| `repos` | No | — | Glob filter for repo names |

### Template variables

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

A `trigger` other than `manual` leaves a cantrip out of the palette, and nothing runs it automatically.

## Ecosystem detection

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

The daemon detects ecosystems in the background after a scan, sync or refresh and saves them with each repository in `config.yaml`. A cantrip with an `ecosystem` is listed only for repositories that carry that tag.
