+++
title = "CLI Reference"
description = "Complete command reference for the arc CLI."
icon = "terminal"
draft = false
toc = true
weight = 200
+++

Arcanum's CLI is invoked as `arc`. All commands support `--help` for inline documentation.

```bash
arc --help
```

## Global Flags

| Flag | Description |
|------|-------------|
| `-v`, `--version` | Print version, git commit, and build date |
| `-h`, `--help` | Show help for any command |

## Commands

| Command | Summary |
|---------|---------|
| [`arc scan`](scan/) | Discover git repositories under a directory and track them. |
| [`arc status`](status/) | Show the status of all tracked repositories. |
| [`arc pull`](pull/) | Pull one or all tracked repositories. |
| [`arc amend`](amend/) | Amend the last commit and force push with lease. |
| [`arc pr`](pr/) | Show GitHub pull request status for tracked repositories. |
| [`arc refresh`](refresh/) | Fetch all remotes and fast-forward eligible branches. |
| [`arc sync`](sync/) | Context-aware sync for default, merged and task branches. |
| [`arc ssh`](ssh/) | Switch a repository origin remote from HTTPS to SSH. |
| [`arc rune`](rune/) | Manage rune plugins. |
| [`arc aspect`](aspect/) | Manage aspect plugins. |
| [`arc cantrip`](cantrip/) | Manage and run cantrips. |
| [`arc codex`](codex/) | Browse the plugin registry. |
| [`arc tls`](tls/) | Manage the dashboard HTTPS certificates. |
| [`arc update`](update/) | Update arcanum to the latest or a specific release. |
| [`arc daemon`](daemon/) | Run the dashboard server and manage its systemd service. |
| [`arc completion`](completion/) | Generate shell completion scripts. |
