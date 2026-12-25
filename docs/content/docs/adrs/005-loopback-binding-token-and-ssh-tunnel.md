---
date: '2026-12-24'
title: 'Loopback Binding, a Per-Start Token and SSH for Remote Access'
draft: false
icon: "vpn_lock"
description: 'Listen on 127.0.0.1 by default, require a token generated at each start, and reach the dashboard remotely through an SSH port forward.'
weight: 5
tags: ["security", "remote-access", "authentication"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

The daemon can run commands and open shells as the user who started it, so reaching its API is close to having that user's login. The dashboard should still open without a sign-in step on the machine itself, and a teammate should be able to reach it on a remote VM. What guards it?

## Considered Options

1. **Loopback listener, automatic token, SSH tunnel for remote use**
2. **Listen on all interfaces** with user accounts and passwords
3. **Listen on loopback with no token**
4. **A reverse proxy** with single sign-on in front of the daemon

## Decision Outcome

Chosen option: **loopback listener, automatic token, SSH tunnel for remote use**. It keeps the daemon off the network, leaves remote authentication to SSH, and avoids building user management for a single-user tool.

- `listen_address` defaults to `127.0.0.1`.
- Each start generates a random 32-byte token. The server writes it into a `<meta>` tag in `index.html`, and the dashboard sends it with every API call.
- `/api/health` and `/api/version` need no token. The version route is open so that a tab holding an old token can still notice that the daemon restarted.
- WebSocket routes take the token as a query parameter, because browsers cannot set headers on a WebSocket request.
- Every request's `Host` header must name the daemon, which stops a domain re-pointed at loopback (DNS rebinding) from reading the page and its token.
- WebSocket upgrades check `Origin`: only same-origin requests and clients that send no `Origin` are accepted by default.
- Two deliberate exceptions exist: origins listed in `allowed_origins`, and the one origin named by `ARCANUM_DEV_ORIGIN` for frontend development. Both can read the token and open a terminal.
- `scripts/arcanum-tunnel-admin.sh` creates a shell-less account whose keys may only forward to the dashboard port. `scripts/arcanum-tunnel.sh` opens the tunnel from a laptop. See [Remote Access](/docs/remote-access/).

## Consequences

### Positive

- Nobody signs in on the local machine, and there are no passwords to store.
- A web page from another origin cannot read the token, so it cannot call the API, unless that origin has been listed as an exception.
- Granting and revoking remote access is adding and removing an SSH key.

### Negative

- The token does not separate users of the same machine: anyone who can load the page over loopback receives it, and so does anyone with a tunnel.
- There are no roles. Everyone who can open the dashboard can do everything in it.
- A restart invalidates the token, so open tabs and scripts have to pick up the new one.
- WebSocket URLs contain the token, so the daemon's request log replaces its value with `REDACTED`; anything else that records URLs, such as a proxy in front, would still see it.
