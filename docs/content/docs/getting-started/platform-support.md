+++
title = "Platform support"
description = "What works on Linux, macOS and Windows, and what to do where something does not."
icon = "devices"
draft = false
toc = true
weight = 105
tags = ["getting-started", "platform", "install", "macos", "wsl"]
+++

Arcanum is built for Linux first. It is also published for macOS, with the gaps listed here. There is no Windows binary: on Windows, run the Linux one under [WSL](https://learn.microsoft.com/windows/wsl/).

| Platform | Release binary |
|----------|----------------|
| Linux, x86-64 | `arc` |
| macOS 13 or later, Apple silicon (from 1.10.0) | `arc-darwin-arm64` |
| macOS 13 or later, Intel (from 1.10.0) | `arc-darwin-amd64` |
| Windows | None. Use `arc` under WSL, on x86-64 |

No binary is published for Linux on ARM.

## Features

In the macOS column, "Yes" means that the feature is expected to work; most of it [has not been tried on a Mac](#what-has-not-been-tested). In the Windows column, "Yes" means as on Linux, inside WSL; [WSL has not been tested](#what-has-not-been-tested) either.

| Feature | Linux | macOS | Windows (WSL only) |
|---------|-------|-------|--------------------|
| CLI, dashboard, Git operations, pull requests | Yes | Expected, not tried | Yes |
| Terminal in the dashboard | Yes | Expected, not tried | Yes |
| [Background service](../service/) (`arc daemon install`, `start`, `logs` and the rest) | Yes, with systemd | No | Yes, if [systemd is enabled](https://learn.microsoft.com/windows/wsl/systemd) in WSL |
| Update from the dashboard, and automatically | Yes | No | Yes, with the service |
| [`arc update`](../../cli-reference/update/) | Yes | Expected, not tried | Yes |
| [`https://arcanum`](../../getting-started/dashboard/#use-the-local-name), without a port | Yes, after set-up | No | Limited: the browser runs on Windows, which does not read the WSL hosts file |
| [HTTPS](../../getting-started/dashboard/#https) by default | Yes | Expected after `arc tls trust`, not tried | No, HTTP unless you turn it on |
| mkcert installed for you | With `apt-get` | No | With `apt-get` |
| Low CPU and I/O priority for the [daily security scan](../../dashboard/repository-detail/#daily-scan) | Yes | No, it runs at the usual priority | Yes |
| Removal of abandoned Zellij sessions | Yes | Exited sessions only, not tried | Yes |
| Telling a running agent session from a reused process id ([Familiars](../../plugins/familiars/)) | Yes | No | Yes |
| [Terminal windows](../../configuration/repositories-and-sync/#terminal_emulator) opened from the dashboard, for a shell or a terminal editor | Yes | Not tried | Not tried |

## macOS gaps and what to do

**There is no service.** `arc daemon` has only `foreground`: the other subcommands do not exist, and running one reports an error. Nothing starts Arcanum at login. Run it in a terminal, and leave that terminal open:

```bash
arc daemon foreground
```

To keep it running after you close the terminal, `nohup arc daemon foreground &` should work, though it has not been tried on a Mac.

`foreground` uses the environment of the shell you start it in, so there is nothing to capture with `refresh-env`. The log is at `~/.local/state/arcanum/logs/arcanum.log`.

**Arcanum does not update itself.** It does not check for new releases either, so it does not tell you when one is out. **Settings → Updates** disables **Auto-update** and **Check for Updates**, and `POST /api/update` answers `409`. Update from a terminal, then stop `arc daemon foreground` and start it again:

```bash
arc update
```

**No `https://arcanum`.** Open the address that `arc daemon foreground` prints, which is <https://127.0.0.1:8420> by default.

**HTTPS needs one set-up step.** Arcanum installs nothing on macOS, so install mkcert first (if you use Firefox, also run `brew install nss`), then trust the certificate:

```bash
brew install mkcert
arc tls trust
```

If `arc daemon foreground` is running, restart it afterwards: it loads the certificate only when it starts.

**Zellij sessions.** Sessions that have exited are still removed. A running session that nothing is attached to is not found, since that needs Linux's `/proc`. List them with `zellij list-sessions` and remove one with `zellij delete-session --force <name>`.

**Familiars.** A session counts as running while a process with its id exists. If macOS has given that id to another process, an ended session is still shown, and its worktree is not offered for pruning. Deleting its file in `~/.claude/sessions` clears it.

**Docs server.** The `hugo serve` that Arcanum starts for a repository's docs is stopped when Arcanum shuts down. If `arc` is killed instead, `hugo` can keep running, since only Linux ends it with its parent. Stop it yourself.

**The binaries are not notarized.** macOS can refuse to run one that a browser downloaded. [Install](../install/#macos) shows how to remove the quarantine attribute.

## What has not been tested

The macOS binaries are built on Linux, and the automated tests run on Linux only. On `main`, after the release step, CI starts the Apple silicon binary on a macOS runner and checks its version, its `daemon` commands, and that `daemon foreground` answers over HTTPS. That is the whole of the testing on a Mac. In particular, these have not been tried:

- the Intel binary;
- `arc tls trust` and `arc update`;
- the terminal in the dashboard, and terminal windows opened from it, editor windows included;
- the `darwin` downloads of the bundled plugins.

The Windows column has not been tested under WSL for this page: it follows from WSL running the Linux binary.

`arc update` replaces the path it was started from. If you start `arc` on macOS through a symlink, expect the update to replace the symlink with the new binary and leave its target as it was. Install the file itself instead.
