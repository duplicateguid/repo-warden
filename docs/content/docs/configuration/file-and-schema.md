+++
title = "File and Schema"
description = "Where the config file lives and what a full one looks like."
icon = "description"
draft = false
toc = true
weight = 410
tags = ["configuration"]
+++

## Location

```
~/.config/arcanum/config.yaml
```

If `XDG_CONFIG_HOME` is set, the file is `$XDG_CONFIG_HOME/arcanum/config.yaml`.

You do not have to create it. Until it exists, Arcanum runs with the defaults, and it writes the file the first time it saves a setting, such as after `arc scan`. A saved file includes the defaults for most keys.

## When changes apply

A running daemon notices edits to the file, including those made by `arc` commands, the next time it reads or saves the config for the dashboard, at the end of a scheduled sync, or when the [daily scan](../repositories-and-sync/#daily_scan) looks for repositories: about a minute after start and then about hourly, also with `daily_scan` off. It ignores a file that is blank or cannot be parsed, such as one caught while an editor is rewriting it, and keeps its current settings.

These keys are read only when the daemon starts, so restart it after changing them: `server_port`, `listen_address`, `allowed_origins`, `tls`, `zellij_reap_interval_minutes`, `zellij_reap_min_age_minutes` and `auto_update`.

## Full example

The values shown are the defaults, apart from the repository paths and the example entries under `repos`, `scan_roots`, `pinned_repos`, `auto_sync_excluded_repos`, `cantrips` and `repo_labels`, which are empty in a new install.

```yaml
repos:
  - path: /home/user/Git/project-alpha
    ecosystems: [golem]            # detected; optional
  - /home/user/Git/project-beta    # a plain path is also accepted
scan_roots:
  - /home/user/Git
pinned_repos:
  - home-user-Git-project-alpha
auto_sync_excluded_repos:
  - home-user-Git-project-beta

server_port: 8420
listen_address: 127.0.0.1
allowed_origins: []
tls:
  enabled:                         # unset: HTTPS, or HTTP under WSL
  cert_file: ""                    # empty: generated certificate
  key_file: ""

refresh_interval: 30               # minutes; 0 turns auto-sync off
auto_update: true
max_session_size_mb: 2.0
terminal_emulator: ""              # empty: ghostty
editor: ""                         # empty: $VISUAL, then $EDITOR
instructions:
  weight_budget_tokens: 8000       # at least 1000
cluster_poll_interval: 300         # seconds
zellij_reap_interval_minutes: 5    # 0 or less: off
zellij_reap_min_age_minutes: 2

worktree_stale_after_days: 7
worktree_auto_prune: false
daily_scan: true                   # scan what has no scan from the last 24 hours
assisted_rebase: false             # an agent resolves a sync's rebase conflicts
jobs:
  enabled: true                    # commands, cantrips, CVE fixes and agent sessions as jobs, with pueue
familiar_poll_interval: 3          # seconds

theme: arcanum
appearance:
  skin: tarot
  ui_font: inter
  ui_font_size: 16
  code_font: jetbrains-mono
  code_font_size: 13
  terminal_font: jetbrains-mono
  terminal_font_size: 13
  card_font: im-fell
  card_font_size: 18
  sidebar_icon_size: small
  workspace_width: comfortable
  density: comfortable
  show_version: true
  label_custom: true
  label_ai: true
  label_state: true
  background_glyphs: auto
repo_labels:
  /home/user/Git/project-alpha:
    custom: the watcher
    suggested: The Builder

pr_display:
  review_decision: true
  ci_status: true
  diff_stats: true
  age: true
  target_branch: true
  draft: true
pr_layout: current
pr_expanded_view: false
pr_cache_ttl_minutes: 120

cantrips:
  outdated:
    description: List outdated Go modules
    run: go list -u -m all
    scope: single
codex:
  source: ""

agent_cli: claude
claude:
  model: default
copilot:
  model: claude-opus-5

notification_preferences:
  schema_version: 1                # keep this; see Notifications
  enabled: true
  categories:
    refresh:  { enabled: true, min_severity: info, include_success: true, desktop: false }
    security: { enabled: true, min_severity: info, include_success: true, desktop: false }
    command:  { enabled: true, min_severity: info, include_success: true, desktop: false }
    job:      { enabled: true, min_severity: info, include_success: true, desktop: false }
    system:   { enabled: true, min_severity: info, include_success: true, desktop: false }
  muted_types: []
  digest:
    enabled: true
    window: 2m
    break_out_errors: true
    include_desktop: true
  desktop_when_hidden: true
  collapse_repeats: true
```

## Environment variables

| Variable | Effect | Default |
|----------|--------|---------|
| `XDG_CONFIG_HOME` | Base directory for the config file and the systemd user unit | `~/.config` |
| `XDG_STATE_HOME` | Base directory for the daemon's log | `~/.local/state` |
| `ARCANUM_DEV_ORIGIN` | One extra browser origin the daemon trusts, for frontend development (see [`allowed_origins`](../server-and-tls/#allowed_origins)) | unset |

## Shell completion

`arc completion` prints a completion script for `bash`, `zsh`, `fish` or `powershell`:

```bash
arc completion bash > ~/.config/arcanum/arc.completion
echo 'source ~/.config/arcanum/arc.completion' >> ~/.bashrc
```

Installing from source with `task dev` sets up bash completion for you.
