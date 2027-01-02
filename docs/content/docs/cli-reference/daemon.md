+++
title = "arc daemon"
description = "Run the dashboard server and, on Linux, manage its systemd service."
icon = "settings"
draft = false
toc = true
weight = 350
tags = ["cli", "daemon", "service"]
+++

## `arc daemon <subcommand>`

Runs the dashboard server, either in the foreground or as a systemd **user** service.

The service is available on Linux only. On macOS, `foreground` is the only subcommand, and the sections below about the other subcommands do not apply. See [Platform support](../../getting-started/platform-support/).

| Subcommand | Description |
|------------|-------------|
| [`install`](#arc-daemon-install) | Set up HTTPS, then install, enable and start the service |
| [`foreground`](#arc-daemon-foreground) | Run the server in your terminal |
| [`remove`](#arc-daemon-remove) | Stop, disable and remove the service |
| [`start`, `stop`, `restart`](#arc-daemon-start-stop-restart) | Control the service |
| [`refresh-env`](#arc-daemon-refresh-env) | Recapture your shell environment for the service |
| [`logs`](#arc-daemon-logs) | Show the server log |

## `arc daemon foreground`

Serves the dashboard and the [REST API](../../api-reference/) until you press `Ctrl+C`. The service runs this command; run it yourself to debug.

{{< cli "daemon-foreground" >}}

| Flag | Default | Description |
|------|---------|-------------|
| `-p`, `--port` | `server_port` from the config (`8420`) | Port to listen on |

- It listens on `listen_address` (default `127.0.0.1`). Anyone who can reach a non-loopback address can read the token and open a terminal as you, so keep the default; a warning is printed otherwise.
- When run from a terminal it opens the dashboard in your browser.
- `Ctrl+C` stops it as [`arc daemon stop`](#arc-daemon-start-stop-restart) does. Press it again to stop a sync instead of waiting for it, and a third time to quit at once. The first press can already interrupt a git command that may ask for a passphrase, such as a push, since it shares the terminal; the service has no terminal, so there it finishes.
- If the service is already running, it is stopped first and started again when you quit.
- The output is also written to the [log file](#arc-daemon-logs). It creates certificates if needed but never asks for `sudo`.

## `arc daemon install`

```bash
arc daemon install
```

1. Unless TLS is off (the default under WSL), sets up trusted HTTPS as [`arc tls trust`](../tls/) does.
2. Captures your shell environment into `~/.config/arcanum/daemon.env`, so the service sees `KUBECONFIG`, `DOCKER_HOST`, your `PATH` and so on.
3. Writes `~/.config/systemd/user/arcanum.service`, then enables and starts it.
4. Enables lingering (`loginctl enable-linger`) so the service starts at boot and survives logout.
5. Opens the dashboard.

`sudo` is only needed for the certificate set-up, or for steps the command cannot do itself, which it prints (such as removing a system-wide service left by an older version). Each `sudo` command of that removal has 2 minutes, and one that takes longer counts as failed. Run `install` again after moving the binary.

With `auto_update` on, the service checks for a new release shortly after starting and then every 24 hours. After an update, open dashboards are told, the service lets a sync under way finish and restarts, and they offer a refresh.

## `arc daemon remove`

```bash
arc daemon remove
```

Stops, disables and deletes the user service. Your configuration and logs stay.

## `arc daemon start`, `stop`, `restart`

{{< cli "daemon-restart" >}}

The same as `systemctl --user start|stop|restart arcanum`. No `sudo` is needed.

Stopping lets a sync, pull, amend or branch refresh that is under way finish, for up to 30 seconds. After that it is stopped, and undoes a rebase that it had begun. Scans are stopped without that wait, and so are fixes, dashboard commands and cantrips that do not run as [background jobs](../../dashboard/jobs/). So is the agent of an [assisted rebase](../sync/#assisted-rebase), whose rebase is rolled back first. Background jobs go on. So `stop` and `restart` usually take a moment, and at most 90 seconds.

> **Note:** A service that was installed by an older version still interrupts a sync on `stop` and `restart`, and may be killed sooner. Run `arc daemon install` once to update it.

`arc` waits up to 2 minutes for `systemctl`. If it gives up, systemd still finishes what it had accepted.

## `arc daemon refresh-env`

{{< cli "daemon-refresh-env" >}}

## `arc daemon logs`

Shows the end of `~/.local/state/arcanum/logs/arcanum.log` (under `$XDG_STATE_HOME` if set). The server rotates the file at 10 MB.

{{< cli "daemon-logs" >}}

| Flag | Default | Description |
|------|---------|-------------|
| `-f`, `--follow` | off | Keep printing new lines |
| `-n`, `--lines` | `50` | Number of lines to show |
