---
date: '2026-12-27'
title: 'Remove the SSH Tunnel Helpers'
draft: false
icon: "portable_wifi_off"
description: 'Drop the scripts and documentation that set up SSH tunnels to the dashboard, since Arcanum is a single-user local tool and nothing used them.'
weight: 18
tags: ["security", "remote-access", "scripts"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-27 |

## Context and Problem Statement

[ADR 005](../005-loopback-binding-token-and-ssh-tunnel/) shipped two scripts: one created a forward-only SSH account on a VM, and the other opened the tunnel from a laptop. A remote-access guide documented both. Arcanum is a single-user local tool, and nobody used the helpers. Should the project keep maintaining them?

## Considered Options

1. **Remove the helpers and their documentation**
2. **Keep the helpers and the guide**
3. **Keep the helpers, drop the guide**

## Decision Outcome

Chosen option: **remove the helpers and their documentation**, because they serve a use that the project does not support and does not test. Keeping them would mean maintaining privileged host scripts with no user behind them.

### Positive Consequences

- The privileged `sshd` and account setup script is gone, and the project no longer documents a remote-access path.
- Loopback binding, the token and the `Host` and `Origin` checks in [ADR 005](../005-loopback-binding-token-and-ssh-tunnel/) are unchanged.

### Negative Consequences

- Reaching a dashboard on another machine is the user's own SSH port forward. It is undocumented and unsupported, and the forward does not trust the daemon's CA (see [ADR 006](../006-local-https-with-trusted-ca/)).
- Anyone who relied on the scripts has to rebuild their setup by hand.

## More Info

`arc ssh` and the in-app terminal are not affected by this decision.

## Links

- Refines [ADR 005](../005-loopback-binding-token-and-ssh-tunnel/)
