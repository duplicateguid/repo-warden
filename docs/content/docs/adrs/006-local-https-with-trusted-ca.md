---
date: '2026-12-24'
title: 'Local HTTPS with a Locally Trusted CA'
draft: false
icon: "https"
description: 'Serve the dashboard over HTTPS by default with a local certificate authority, and set up trust once at install time.'
weight: 6
tags: ["security", "tls", "mkcert"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

The dashboard runs on the user's own machine, where no public certificate authority will issue a certificate for `localhost` or `arcanum`. Plain HTTP is simple; HTTPS needs a certificate that every browser accepts without a warning. Which should be the default, and who installs the trust?

## Considered Options

1. **HTTPS by default with a local CA**, trusted during installation
2. **HTTP only**, relying on the loopback listener
3. **A self-signed certificate**, leaving each user to accept the browser warning

## Decision Outcome

Chosen option: **HTTPS by default with a local CA**, because traffic that carries an access token and terminal input is then encrypted, and one interactive step at install time is enough to avoid warnings from then on.

- When `tls.enabled` is unset, HTTPS is on everywhere except under WSL, where a Linux server and a Windows browser do not share a trust store. An explicit value always wins.
- `arc daemon install` and `arc tls trust` run the privileged part: installing mkcert where `apt-get` is available, and adding the CA to the system and browser trust stores.
- The daemon never asks for elevated rights. It creates or renews certificates in the config directory and serves them.
- Certificates come from mkcert when it is present, and from Go's `crypto` packages otherwise.
- `tls.cert_file` and `tls.key_file` replace the generated pair.

## Consequences

### Positive

- Browsers show the dashboard as secure, with no exception to click through.
- The unprivileged daemon can renew its own server certificate.

### Negative

- Installation may ask for `sudo` once.
- A CA key sits in the user's config directory, and whoever can read it can issue certificates that this machine trusts.
- Without mkcert, browsers that keep their own trust store can still warn on Linux. On macOS no trust store gets the CA at all, so browsers warn until mkcert is installed and `arc tls trust` has run.
- If a certificate cannot be generated, the daemon logs the failure and serves HTTP.
- A browser on another machine that reaches the daemon through a port forward does not trust this machine's CA, so it warns.
