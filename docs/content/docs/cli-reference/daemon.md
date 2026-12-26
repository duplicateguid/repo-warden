+++
title = "arc daemon"
description = "Run the dashboard server and manage its systemd service."
icon = "settings"
draft = false
toc = true
weight = 350
+++

## `arc daemon foreground [-p PORT]`

Run the web dashboard and REST API server in the foreground. This is primarily
used by the systemd service (`ExecStart … daemon foreground`); run it directly
only for manual testing or debugging.

```bash
arc daemon foreground
arc daemon foreground -p 9090
```

The server:
- Serves the embedded React dashboard at the root URL
- Exposes the [REST API](../../api-reference/) at `/api/*`
- Supports CORS for development with a separate Vite frontend
- Writes logs to `~/.local/state/arcanum/logs/arcanum.log` (and stdout when running in foreground)

| Flag | Default | Description |
|------|---------|-------------|
| `-p`, `--port` | `8420` (or from config) | Port to listen on |

Press `Ctrl+C` to stop the server.

**Service-aware behavior:** If the arcanum daemon is running (see `arc daemon`), `arc daemon foreground` will automatically stop the service, run in the foreground, and restore the service when you press `Ctrl+C`. This makes it easy to debug without manually managing the service.

> **Note:** TLS trust is *not* configured here. The CA is installed into your
> trust stores once, interactively, by `arc daemon install` (see below). The
> foreground/daemon process only loads the already-generated certificates and
> never needs `sudo`.

---

## `arc daemon <subcommand>`

Manage the arcanum systemd background service.

```bash
arc daemon install     # Set up TLS trust, then install, enable, and start the service
arc daemon foreground  # Run the dashboard in the foreground (manual testing)
arc daemon remove      # Stop, disable, and remove the service
arc daemon start       # Start the service
arc daemon stop        # Stop the service
arc daemon restart     # Restart the service
arc daemon refresh-env # Recapture the shell environment for the service
arc daemon logs        # View service logs
```

### `arc daemon install`

Installs arcanum as a systemd service that runs `arc daemon foreground` in the background. This:
1. Sets up trusted HTTPS (unless TLS is disabled, e.g. on WSL): ensures `mkcert` and `libnss3-tools` are installed (installing them automatically if missing), generates the CA and server certificates, and installs the CA into the system **and** browser (Firefox/Chromium NSS) trust stores
2. Creates `~/.config/systemd/user/arcanum.service` (a user unit — no sudo required)
3. Enables lingering via `loginctl enable-linger` so the service starts at boot and survives logout
4. Creates the `~/.local/state/arcanum/logs/` log directory (rotated in-process, capped at 10 MB)
5. Enables the service (starts on boot) and starts it immediately

It also captures the current shell's environment (`KUBECONFIG`, `DOCKER_HOST`, custom paths and so on) into `~/.config/arcanum/daemon.env` for the service.

Creating the unit, enabling it and starting it need no elevation at all. `arc
daemon install` may still prompt once for your `sudo` password, but only for
TLS setup (installing `mkcert`/`libnss3-tools` and the CA into the system trust
store), for removing a legacy system-scope unit left by an older install, and
on the rare system where `loginctl enable-linger` is not permitted by polkit.
After it completes, HTTPS works in every browser with no follow-up commands.

**Automatic updates:** When Arcanum is running as the systemd service and `auto_update` is enabled, it performs an update check about 10 seconds after startup and then every 24 hours. If a new release is applied, the daemon sends a `system.update` notification to connected browsers, waits 5 seconds so clients can receive it, and then restarts via systemd. An update applied from the dashboard (Settings → Updates, or `POST /api/update`) notifies and restarts the service the same way, and the settings page reloads once the restarted server reports the new version.

**Web UI behavior after an update:** Open dashboards detect that the backend version changed and show a staleness banner with a **Refresh** button. After you refresh into the new frontend bundle, Arcanum shows a **What's New** dialog for the new version.

### `arc daemon remove`

Stops, disables, and removes the systemd user unit. Errors are silently ignored (safe to run even if the service doesn't exist).

### `arc daemon start` / `stop` / `restart`

Standard service lifecycle commands. Equivalent to `systemctl --user start|stop|restart arcanum` — no sudo required.

### `arc daemon refresh-env`

Recaptures the current shell's environment into `~/.config/arcanum/daemon.env`. Run `arc daemon restart` afterwards.

### `arc daemon logs`

Tails the log file at `~/.local/state/arcanum/logs/arcanum.log`.

| Flag | Default | Description |
|------|---------|-------------|
| `-f`, `--follow` | `false` | Follow log output (like `tail -f`) |
| `-n`, `--lines` | `50` | Number of lines to show |

```bash
arc daemon logs -f         # Follow live
arc daemon logs -n 100     # Show last 100 lines
```
