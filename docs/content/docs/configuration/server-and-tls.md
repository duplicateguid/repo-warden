+++
title = "Server and TLS"
description = "Port, network address, HTTPS, updates, background polling and logs."
icon = "dns"
draft = false
toc = true
weight = 430
tags = ["configuration", "daemon", "tls", "update"]
+++

## Network

| Key | Type | Default |
|-----|------|---------|
| `server_port` | integer | `8420` |
| `listen_address` | string | `127.0.0.1` |
| `allowed_origins` | list of origins | `[]` |

### `server_port`

The port of the dashboard and its API. `0` means the default. The `--port` / `-p` flag overrides it for one run:

```bash
arc daemon foreground -p 9090
```

Restart the daemon after changing it.

### `listen_address`

The address the daemon binds to. Keep the loopback default. The daemon warns at startup when the address is not loopback: anyone who can reach the port can read the auth token and open a terminal as you.

The dashboard page contains the auth token and is served without authentication, so any local process or user that can reach the port can get it. Do not run Arcanum on a shared multi-user machine.

### `allowed_origins`

Extra browser origins, such as `https://dash.example.com`. A listed origin is trusted completely: it can read the auth token and open a terminal. Empty entries and `null` are ignored with a startup warning.

The daemon also checks where each request is addressed and where it comes from:

- **Host header**, on every request. Allowed: `localhost`, loopback IP addresses, `arcanum` (see below), the `listen_address` (any IP address when it is a wildcard such as `0.0.0.0`) and the hosts of `allowed_origins`. Ports are ignored. Anything else gets `421`.
- **WebSocket origin**. Allowed: no `Origin` header, the same origin as the request, an entry in `allowed_origins`, or the development origin. Anything else gets `403`. "Same origin" includes the scheme, so a TLS-terminating proxy in front of a plain-HTTP daemon needs its `https://` origin listed.

The bare host `arcanum` is accepted over HTTPS. Over plain HTTP it is accepted only when `/etc/hosts` contains `127.0.0.1 arcanum` and the daemon is not running under WSL; otherwise list the origin with its port, such as `http://arcanum:8420`. The hosts file is read at startup.

The development origin is off unless the `ARCANUM_DEV_ORIGIN` environment variable is set when the daemon starts, for example to `http://localhost:5173`.

## HTTPS

### `tls`

| Key | Type | Default |
|-----|------|---------|
| `tls.enabled` | boolean | unset: HTTPS, or HTTP under WSL |
| `tls.cert_file` | path | empty: the generated certificate |
| `tls.key_file` | path | empty: the generated key |

`enabled: true` serves HTTPS and `enabled: false` serves HTTP on every platform. Arcanum generates its certificate in `~/.config/arcanum/tls/`; `cert_file` and `key_file` replace it with your own. See [`arc tls`](../../cli-reference/tls/) to trust the generated certificate.

The generated certificate is for `localhost`, `127.0.0.1`, `::1` and `arcanum` (and, without mkcert, the machine's hostname). Its authority is valid for 10 years. The server certificate is renewed when it is within 30 days of expiry.

Without [mkcert](https://github.com/FiloSottile/mkcert), only the system trust store gets the authority, so browsers may still warn; `arc tls trust` tries again. On macOS no trust store gets it until you run `brew install mkcert` and then `arc tls trust`. Under WSL with HTTPS on, the authority is also added to the Windows trust store.

With HTTPS off, the auth token and everything you type in the terminal travel unencrypted.

## Commands and the token

The startup output and the log show only the first 8 characters of the auth token; the full token is in the served dashboard page.

The dashboard's buttons run only `arc`, `git`, `gol`, `kubectl` and `helm` commands, at most 3 at a time for one repository and 10 in total. Those that run as [background jobs](../../dashboard/jobs/) are counted apart, and more than 10 of them wait their turn. This is not a security boundary: the terminal is a full shell.

## Updates

### `auto_update`

| Type | Default |
|------|---------|
| boolean | `true` |

When on, the daemon on Linux checks for a newer release shortly after it starts and then every 24 hours, and replaces its own binary. Set it to `false`, or use the toggle in **Settings → Updates**, to stop that; [`arc update`](../../cli-reference/update/) still updates by hand. On macOS the setting has no effect: the daemon never updates itself. See [Platform support](../../getting-started/platform-support/).

When an update is applied while the dashboard is open, it shows a notification and a refresh banner, then **What's New** after the reload.

## Background polling

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `cluster_poll_interval` | integer (seconds) | `300` | How often the dashboard refreshes cluster health; `0` turns it off. In **Settings → General** while the cluster aspect is enabled |
| `zellij_reap_interval_minutes` | integer | `5` | How often abandoned Zellij sessions are removed; `0` or negative turns this off. On macOS only exited sessions are removed |
| `zellij_reap_min_age_minutes` | integer | `2` | How old an abandoned session must be before it is removed; `0` means the default |

Each Zellij command of a sweep is stopped after 30 seconds, and a sweep goes on to every session. Only the last sweep, made as the daemon stops, has a limit on the whole, of 10 seconds.

A sweep can therefore take minutes. A running session that a client has attached to by the time its turn comes is kept, and one that had exited is removed without `--force`, so Zellij refuses if it has been resurrected.

Zellij 0.46 adds about 5 seconds to every command for each session that does not answer, so from six such sessions on no command ends in time. It also does not end the server of such a session: find its `zellij --server` process with `ps` and end it yourself.

## Logs

The daemon logs to `~/.local/state/arcanum/logs/arcanum.log` (under `XDG_STATE_HOME` if set). `arc daemon foreground` also prints to the terminal. The log is rotated when it passes 10 MB, keeping four gzipped archives; no `logrotate` setup is needed.
