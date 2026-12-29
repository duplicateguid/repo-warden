+++
title = "CLI Reference"
description = "Complete command reference for the arc CLI."
icon = "terminal"
draft = false
toc = true
weight = 200
tags = ["cli"]
+++

Arcanum's command line is `arc`. Every command and subcommand accepts `--help`.

{{< cli "version" >}}

## Global flags

| Flag | Description |
|------|-------------|
| `-h`, `--help` | Show help for a command |
| `-v`, `--version` | Print the version, git commit and build date (on `arc` itself only) |

## Naming a repository

Commands that take `[repo-name]` accept the repository's directory name (`atlas-api`), the end of its path (`work/atlas-api`) or its full path. If two tracked repositories share a name, the first one tracked wins, so use a longer path.

A command that fails prints the error followed by its usage and exits non-zero. A batch run (`--all`) reports failures per repository and still exits zero, unless you interrupt it.

## Time limits and interrupts

Git commands that `arc` runs are stopped when they take too long: 30 seconds for one that reads the repository, 5 minutes for one that changes it or talks to a remote. The repository is then reported as failed, with the command that was stopped. Run a fetch that needs longer in a terminal.

Git never asks for a user name or password. For an HTTPS remote, set up a credential helper or switch to SSH with [`arc ssh`](ssh/).

Ctrl-C ends the command and starts no further repository, and the exit code is non-zero. What git is doing at that moment decides what happens first:

- Reads, fetches, pushes, commits, rebases and merges that need a commit are stopped. A rebase is undone; a stopped merge is left as git leaves it.
- Fast-forwards, checkouts, resets and stashing finish, since stopping them would leave half of the files changed. So does checking out submodule commits that were already fetched; fetching a submodule stops.

A [sync](sync/) then puts back the changes it had set aside. A second Ctrl-C ends `arc` without that. The next sync of the repository then moves your changes to `git stash list` and [says so](sync/#uncommitted-changes).

## Commands

| Command | Summary |
|---------|---------|
| [`arc scan`](scan/) | Discover git repositories under a directory and track them. |
| [`arc status`](status/) | Show the status of all tracked repositories. |
| [`arc pull`](pull/) | Pull one or all tracked repositories. |
| [`arc refresh`](refresh/) | Fetch all remotes and fast-forward eligible branches. |
| [`arc sync`](sync/) | Context-aware sync for default, merged and task branches. |
| [`arc amend`](amend/) | Amend the last commit and force push with lease. |
| [`arc pr`](pr/) | Show open GitHub pull requests for tracked repositories. |
| [`arc ssh`](ssh/) | Switch a repository's origin remote from HTTPS to SSH. |
| [`arc rune`](rune/) | Manage rune plugins. |
| [`arc aspect`](aspect/) | Manage aspect plugins. |
| [`arc cantrip`](cantrip/) | Manage and run cantrips. |
| [`arc codex`](codex/) | Browse the plugin registry. |
| [`arc tls`](tls/) | Manage the dashboard's HTTPS certificates. |
| [`arc update`](update/) | Update Arcanum to the latest release. |
| [`arc daemon`](daemon/) | Run the dashboard server and, on Linux, manage its systemd service. |
| [`arc completion`](completion/) | Generate shell completion scripts. |

Installed [runes](../plugins/runes/) add further commands of their own.
