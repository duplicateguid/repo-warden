+++
title = "arc update"
description = "Update arcanum to the latest release."
icon = "system_update_alt"
draft = false
toc = true
weight = 340
tags = ["cli", "update", "release"]
+++

## `arc update`

Installs the latest GitHub release if it is newer than the current one.

{{< cli "update" >}}

When a new version is installed, `arc` prints `✓ Updated to <version>` and runs the same command again with the new binary.

- The [GitHub CLI](https://cli.github.com) (`gh`) must be installed. Without it nothing is updated, although the command still reports `Already up to date`. Development builds (version `dev`) are never updated.
- [Releases](../../releases/) are built for Linux/amd64 and, from 1.10.0, for macOS on arm64 and amd64. On any other platform the update fails and the installed binary is kept.
- `arc update` does not restart a running server. Restart it yourself: `arc daemon restart` on Linux; on macOS, stop `arc daemon foreground` and start it again.
- The download's SHA-256 is checked against the release's `SHA256SUMS`. If that file is missing, does not list the downloaded binary exactly once or does not match, nothing is installed.
- A failed download leaves the current binary in place. So does one that takes longer than 10 minutes, or that you stop with Ctrl-C.
- Install `arc` somewhere you can write (for example `~/bin`) so the dashboard can update it. Under `/usr`, the updater needs `sudo -n` for `install`, `mv` and `rm`; if that is not available, run `sudo arc update` from a terminal.

## Installing a specific release

To roll back or pin a version, name it:

```bash
arc update --version 1.7.1
```

This installs that release once, newer or older, and does not run the command again afterwards. A leading `v` is ignored. If it is already the installed version, `arc` says so and does nothing.

> **Warning:** Before 1.9.1, `arc update --version` kept reinstalling until interrupted. If the `arc` you are running is that old, download the release yourself and replace the binary:

```bash
gh release download 1.7.1 --repo duplicateguid/repo-warden --pattern arc --pattern SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
install -m 755 arc ~/bin/arc
```

Releases that old have no macOS binary, and neither has any release before 1.10.0, so a Mac cannot go back further than that.

With [`auto_update`](../../configuration/) on (the default), the service moves you to the latest release again at its next check, so turn it off to stay on an older one.
