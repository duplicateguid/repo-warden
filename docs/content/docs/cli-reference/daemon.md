+++
title = "arc daemon"
description = "Run the dashboard server and manage its systemd service."
icon = "settings"
draft = false
toc = true
weight = 350
tags = ["cli", "daemon", "service"]
+++

## `arc daemon <subcommand>`

Runs the dashboard server, either in the foreground or as a systemd **user** service.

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

```console
$ arc daemon foreground -p 18457
  Arcanum — Git Repository Manager

  TLS: disabled by config (tls.enabled: false) — serving plain HTTP
  Bare URL: could not bind :80 (listen tcp 127.0.0.1:80: bind: address already in use) — using the configured port
  Dashboard → http://127.0.0.1:18457
  Auth token: 0e1dc21d…
  Press Ctrl+C to stop

  Auto-refresh: disabled (set refresh_interval > 0 to enable)
  Auto-update: disabled
  Zellij reaper: every 5m0s (min age 2m0s)
```

| Flag | Default | Description |
|------|---------|-------------|
| `-p`, `--port` | `server_port` from the config (`8420`) | Port to listen on |

- It listens on `listen_address` (default `127.0.0.1`). Anyone who can reach a non-loopback address can read the token and open a terminal as you, so keep the default; a warning is printed otherwise.
- When run from a terminal it opens the dashboard in your browser.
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

`sudo` is only needed for the certificate set-up, or for steps the command cannot do itself, which it prints (such as removing a system-wide service left by an older version). Run `install` again after moving the binary.

With `auto_update` on, the service checks for a new release shortly after starting and then every 24 hours. After an update, open dashboards are told, the service restarts, and they offer a refresh.

## `arc daemon remove`

```bash
arc daemon remove
```

Stops, disables and deletes the user service. Your configuration and logs stay.

## `arc daemon start`, `stop`, `restart`

```console
$ arc daemon restart
✓ Service restarted.
```

The same as `systemctl --user start|stop|restart arcanum`. No `sudo` is needed.

## `arc daemon refresh-env`

```console
$ arc daemon refresh-env
✓ Environment captured to /home/dev/.config/arcanum/daemon.env
  › run 'arc daemon restart' for changes to take effect
```

## `arc daemon logs`

Shows the end of `~/.local/state/arcanum/logs/arcanum.log` (under `$XDG_STATE_HOME` if set). The server rotates the file at 10 MB.

```console
$ arc daemon logs -n 3
  Auto-refresh: disabled (set refresh_interval > 0 to enable)
  Auto-update: disabled
  Zellij reaper: every 5m0s (min age 2m0s)
```

| Flag | Default | Description |
|------|---------|-------------|
| `-f`, `--follow` | off | Keep printing new lines |
| `-n`, `--lines` | `50` | Number of lines to show |
