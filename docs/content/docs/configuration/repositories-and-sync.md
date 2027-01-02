+++
title = "Repositories and Sync"
description = "Tracked repositories, automatic sync, and running things in them."
icon = "sync"
draft = false
toc = true
weight = 420
tags = ["configuration", "repositories", "sync"]
+++

## Tracked repositories

| Key | Type | Default |
|-----|------|---------|
| `repos` | list | `[]` |
| `scan_roots` | list of paths | `[]` |
| `pinned_repos` | list of repository IDs | `[]` |
| `auto_sync_excluded_repos` | list of repository IDs | `[]` |

### `repos`

The git repositories Arcanum tracks. Each entry is a plain path to a working tree, or a mapping:

| Field | Description |
|-------|-------------|
| `path` | Root of the working tree |
| `ecosystems` | Detected ecosystem tags; optional |
| `ecosystem_paths` | Map of ecosystem tag to the directories, relative to the repository, where it was found; optional |

`arc scan <path>` adds repositories. Remove one in **Settings → Repositories** or by deleting its entry.

### `scan_roots`

Directories you have scanned. They are stored for reference and are not re-scanned on startup. Run `arc scan`, or add the directory in **Settings → Repositories**, to scan again.

### `pinned_repos`

Repositories pinned to the top of the dashboard, set with the pin toggle on a repository card. A repository ID is derived from its absolute path, for example `home-user-Git-my-project`.

### `auto_sync_excluded_repos`

Frozen repositories. The scheduled sync and **Sync all** skip them and report them with the detail `excluded from auto-sync`. Syncing one of them on its own still works. Set it with the snowflake toggle on a repository card.

## Automatic sync

### `refresh_interval`

| Type | Default |
|------|---------|
| integer (minutes) | `30` |

How often the daemon syncs every tracked repository; `0` turns it off. It is on by default.

Each run does what [`arc sync --all`](../../cli-reference/sync/) does, which is more than a fetch: it fast-forwards the default branch, rebases a checked-out task branch onto it and pushes with `--force-with-lease`, and removes a checked-out branch whose remote was deleted after merging, [keeping](../../cli-reference/sync/#merged-branches) one that may have unpushed commits. [Uncommitted changes](../../cli-reference/sync/#uncommitted-changes) are never touched: a repository that cannot be synced with them in place is reported as blocked, and every later run tries again. To keep a repository out of it, freeze it.

A checkout that you are already syncing, pulling or amending from the dashboard is left out of the run and counted as skipped. Likewise, the dashboard skips or refuses a repository that the run is busy with. Worktrees of one repository are synced one after another.

A remote that does not answer fails its repository after 5 minutes, and the run goes on with the others. Nobody is there to answer a prompt, so a remote needs an SSH key or a credential helper that works without one. Stopping the daemon stops a run under way.

A change needs no restart, and does not cut off a run under way. The next run is one new interval after the daemon notices the change, or after the run under way ends.

A change made in the dashboard is noticed at once. An edit of the [file](../file-and-schema/#when-changes-apply) is noticed when the daemon next reads or saves the config for the dashboard, which a visible dashboard does every half minute, at the end of a scheduled sync, or when the [daily scan](#daily_scan) looks for repositories: about a minute after start and then about hourly, also with `daily_scan` off. So with `0`, turning it on in the file takes effect without the dashboard being opened.

A repository in which a run changed something is then [scanned for vulnerabilities](../../dashboard/repository-detail/#security), one repository at a time, and a golem repository is built before that. Repositories without changes are left to the [daily scan](#daily_scan).

To have each run also remove finished worktrees, see [`worktree_auto_prune`](../worktrees-and-familiars/#worktree_auto_prune).

### `assisted_rebase`

| Type | Default |
|------|---------|
| boolean | `false` |

While on, a sync of the daemon that stops a rebase on a conflict leaves it stopped and has the [agent CLI](../ai-cli/#what-the-assisted-rebase-runs) resolve it in your working tree. Arcanum checks the result and force pushes it with a lease, or rolls the rebase back. See [Assisted rebase](../../cli-reference/sync/#assisted-rebase) for what is accepted, how to go back and what it can cost you. It does not apply to `arc sync`. Set it in **Settings → General**, as **Assisted rebase**. A change applies from the next sync; it does not stop an agent that is at work.

## Security scans

### `daily_scan`

| Type | Default |
|------|---------|
| boolean | `true` |

While on, the daemon [scans in the background](../../dashboard/repository-detail/#daily-scan) each tracked repository whose last security scan is more than 24 hours old, or that has none. It does not depend on `refresh_interval`. Set it in **Settings → General**, as **Daily security scan**.

A change needs no restart. Turning it off does not cancel a scan that is already queued or running. Turning it on takes effect at the next look for repositories that are due, within an hour.

## Background jobs

### `jobs.enabled`

| Type | Default |
|------|---------|
| boolean | `true` |

While on, and with [pueue](../../dashboard/jobs/#what-you-need) installed, work runs in [background jobs](../../dashboard/jobs/), which go on when the page is closed or the daemon restarts. Off, it runs as it does without pueue. Without pueue the setting changes nothing. Set it in **Settings → General**, as **Background jobs**.

A change needs no restart. Turning it off does not stop the jobs there are: they go on, and you can still see, cancel and dismiss them.

## Terminal and command output

### `terminal_emulator`

| Type | Default |
|------|---------|
| string | empty, which means `ghostty` |

The command that opens when you ask the dashboard for a terminal window: on a repository, in a worktree, or to resume an agent session. Set it in **Settings → General**.

The emulator must accept `--working-directory=<directory>`, and `-e <command> <arguments>` for resuming a session and for [terminal editors](#editor). Arcanum always opens a new window and does not use Zellij for it. Opening windows has not been tried on macOS, where the emulator's command must be on your `PATH`.

When Arcanum runs as a systemd service, the window is started with `systemd-run --user --scope`, so restarting or updating Arcanum leaves it open. Without `systemd-run`, the windows close with the service.

With arguments after `-e`, the emulator must run them as they are. Ghostty does since version 1.2; older versions pass them through a shell, which would act on special characters in a file name.

### `editor`

| Type | Default |
|------|---------|
| string | empty, which means `$VISUAL`, then `$EDITOR` |

The command that opens a repository, or a file in it, in your editor. It may have arguments, such as `code --new-window`, and the path is added as the last one. Put quotes around a part that contains spaces: `"/opt/My Editor/bin/edit" --wait`. No shell reads the command, so `~`, variables and backslash escapes are not expanded. A command without a slash must be on your `PATH`.

While the setting is empty, Arcanum looks for `$VISUAL` and `$EDITOR` in its own environment, then asks your login shell. If neither has one, opening a file fails with a message that says to set `editor`.

When Arcanum runs as a service, its own environment includes the `$VISUAL` and `$EDITOR` that `arc daemon install` saved. A later change in your shell profile is not picked up until you [capture the environment again](../../getting-started/service/#environment-variables). Setting `editor` avoids this.

Editors that run in a terminal open in a window of your [`terminal_emulator`](#terminal_emulator): `vi`, `vim`, `nvim`, `nano`, `hx`, `helix`, `micro`, `kak`, `emacs -nw` and `emacsclient -t` or `-nw`. Any other command is started on its own and must open its own window. To use another terminal editor, set a command that starts your terminal with it, such as `alacritty -e joe`. As with terminal windows, a systemd service starts it with `systemd-run --user --scope`.

A change applies without a restart.

### `max_session_size_mb`

| Type | Default |
|------|---------|
| number (MB) | `2.0` |

The size limit of each repository's command history. Output of commands run from the dashboard is saved under `~/.config/arcanum/sessions/` and restored when you reopen the repository. Over the limit, older entries lose their output lines first and are then removed; the five most recent are always kept. `0` turns history off. The value applies without a restart.
