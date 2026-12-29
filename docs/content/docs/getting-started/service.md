+++
title = "Service and Updates"
description = "Control the background service, read its logs and keep Arcanum up to date."
icon = "settings"
draft = false
toc = true
weight = 140
tags = ["getting-started", "daemon", "service", "update"]
+++

The service is for Linux, including WSL with systemd. macOS has no service: run [`arc daemon foreground`](../../getting-started/dashboard/#start-the-daemon) in a terminal, and see [Platform support](../platform-support/#macos-gaps-and-what-to-do). Of this page, only [Updates](#updates) from a terminal applies there.

## Manage the service

```bash
arc daemon start
arc daemon stop
arc daemon restart       # apply configuration changes
arc daemon logs -f       # follow the log
arc daemon logs -n 200   # show the last 200 lines (default 50)
arc daemon remove        # stop and uninstall the service
```

Stopping waits for a sync under way, so it can take [up to 90 seconds](../../cli-reference/daemon/#arc-daemon-start-stop-restart).

The log is at `~/.local/state/arcanum/logs/arcanum.log`. It rotates at 10 MB, and four compressed archives are kept.

## Environment variables

The service does not inherit your shell. `arc daemon install` saves your shell's environment (`PATH`, `KUBECONFIG`, `DOCKER_HOST` and the rest) to `~/.config/arcanum/daemon.env`. After changing it, capture it again and restart:

```bash
arc daemon refresh-env
arc daemon restart
```

## Updates

Updating needs the [GitHub CLI](https://cli.github.com) (`gh`), signed in. Without `gh`, Arcanum does not update, and reports that it is already up to date.

**Automatically** (not on macOS). The daemon checks for a new release shortly after it starts and then every 24 hours, installs it and restarts once a sync under way has finished. To turn this off, set `auto_update: false` in `~/.config/arcanum/config.yaml`, or switch off **Auto-update** in the dashboard's Settings.

**From the dashboard** (not on macOS). Select **Check for Updates** in Settings.

**From a terminal.** Run the update, then restart the service so that it uses the new binary:

```bash
arc update
arc daemon restart
```

On macOS, run `arc update`, then stop `arc daemon foreground` and start it again.

**Going back to an earlier release.** Turn off automatic updates first, or the daemon will upgrade again. Then name the release, and restart the service (on macOS, restart `arc daemon foreground`; releases before 1.10.0 have no macOS binary):

```bash
arc update --version 1.7.1
arc daemon restart
```

If the `arc` you are running is older than 1.9.1, follow [Install a release](../install/#install-a-release) instead, naming the release after `download`: its `--version` keeps reinstalling until interrupted.

**From a release older than 1.0.0.** Repository IDs changed in 1.0.0, and only releases 1.0.0 to 1.9.8 move saved history, scan results, pins and auto-sync exclusions onto the new ones. Turn off automatic updates first, as under **Automatically** above. Then install 1.9.8, as [Install a release](../install/#install-a-release) shows, naming it after `download`, and start the daemon once before upgrading further. If the daemon is already running, restart it instead with `arc daemon restart`.

## Upgrading from a system-wide service

Early versions installed a system service at `/etc/systemd/system/arcanum.service`. `arc daemon install` replaces it with the user service, keeping your log history. It needs root for this and does not prompt, so authenticate first:

```bash
sudo -v
arc daemon install
```

If it cannot get root, it leaves the old service in place and prints the commands to run.
