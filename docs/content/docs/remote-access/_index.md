+++
title = "Remote Access"
description = "Let teammates reach the loopback-bound Arcanum dashboard over a hardened SSH tunnel."
icon = "vpn_lock"
draft = false
toc = true
weight = 480
+++

The Arcanum daemon binds the dashboard to **`127.0.0.1`** (loopback only) on port
`8420` and, once [host setup](../architecture/#host-setup-internalhostsetup) allows it,
also on `443`. That means the dashboard is **not reachable
from off the VM** by design — there is no need to expose it on `0.0.0.0` or open
it through a firewall. Teammates reach it through an SSH **local port-forward**
instead, which keeps the surface area to a single account locked down to one
purpose.

Two helper scripts in [`scripts/`](https://github.com/duplicateguid/repo-warden/tree/main/scripts)
automate both ends. They assume port `443`; if the daemon on the VM serves only
`8420`, set `ARC_DASH_PORT=8420` for the admin script and use `ssh -N -L` directly on
the laptop, since `arcanum-tunnel.sh` always targets `443`.

> **Do not** change `listen_address` to `0.0.0.0` to "make it easier". That
> exposes the dashboard directly and defeats the loopback design. Keep it
> `127.0.0.1` and tunnel.

## On the VM: `arcanum-tunnel-admin.sh`

Run this **on the VM, as root** (or via `sudo`). It creates a dedicated,
shell-less `arctunnel` user whose SSH keys can do nothing except forward a local
port to the dashboard — no shell, no PTY, no agent/X11 forwarding, no remote
(`-R`) forwards.

```bash
# One-time setup: create the user + harden sshd
sudo scripts/arcanum-tunnel-admin.sh setup

# Onboard a teammate (inline key or path to their .pub file)
sudo scripts/arcanum-tunnel-admin.sh add alice ~/keys/alice.pub

# See who has access
sudo scripts/arcanum-tunnel-admin.sh list

# Offboard
sudo scripts/arcanum-tunnel-admin.sh remove alice
```

### What `setup` does

- Creates `arctunnel` with `/usr/sbin/nologin` as its shell.
- Prepares `~/.ssh/authorized_keys` (`700`/`600`, correct ownership).
- Writes `/etc/ssh/sshd_config.d/arctunnel.conf` restricting the account:

  ```text
  Match User arctunnel
      AllowTcpForwarding local
      X11Forwarding no
      AllowAgentForwarding no
      PermitTTY no
      ForceCommand /usr/sbin/nologin
      PermitOpen 127.0.0.1:443
  ```

- Validates with `sshd -t` and reloads sshd.

### How a key is locked down

Each `add` appends a forward-only line tagged so `list`/`remove` stay reliable:

```text
restrict,port-forwarding,permitopen="127.0.0.1:443" ssh-ed25519 AAAA...alice arctunnel-alice
```

`restrict` turns everything off; `port-forwarding` re-enables just forwarding;
`permitopen` confines the local (`-L`) destination to the dashboard. (`permitopen`
governs `-L`; `permitlisten` would govern `-R`, which this account never needs.)

### Environment overrides

| Variable | Default | Purpose |
|----------|---------|---------|
| `ARC_TUNNEL_USER` | `arctunnel` | Name of the tunnel account |
| `ARC_DASH_PORT` | `443` | Dashboard loopback port to permit |

## On a laptop: `arcanum-tunnel.sh`

Teammates run this locally to open the tunnel and browse the dashboard at
`https://localhost:8443`.

```bash
# Open the tunnel (Ctrl-C to close)
scripts/arcanum-tunnel.sh -H vm.example.com

# Print a ~/.ssh/config block instead of connecting
scripts/arcanum-tunnel.sh -H vm.example.com --print-config
```

| Flag | Default | Purpose |
|------|---------|---------|
| `-H <host>` | — (required) | VM hostname or IP |
| `-u <user>` | `arctunnel` | SSH user on the VM |
| `-p <port>` | `8443` | Local port to listen on |
| `-i <identity>` | — | SSH private key file |
| `--print-config` | — | Emit a `~/.ssh/config` snippet and exit |

Open the tunnel as `localhost` (preferred) or `127.0.0.1`. The daemon answers any
other hostname with `421` unless it is the host of an
[`allowed_origins`](../configuration/#listen_address-and-allowed_origins) entry.
The name `arcanum` also works over TLS; over plain HTTP it follows the
[`arcanum` host rule](../configuration/#listen_address-and-allowed_origins).

Once connected, open **`https://localhost:8443`**. Expect a certificate warning:
the daemon's cert is signed by a CA local to the VM, which your laptop does not
trust.

## Operational notes

- **Firewall:** only port `22` needs to be reachable by teammates; `443`/`8420`
  stay closed at the network edge.
- **Key-only auth:** since the account is internet-reachable, set
  `PasswordAuthentication no` and consider `fail2ban` on sshd.
- **Audit trail:** each connection is logged by its key comment in
  `journalctl -u ssh` / `/var/log/auth.log`.
- **Kill a live session after removing a key:** `sudo pkill -u arctunnel`.
