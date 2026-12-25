+++
title = "arc tls"
description = "Manage the dashboard HTTPS certificates."
icon = "lock"
draft = false
toc = true
weight = 330
+++

## `arc tls`

Manage the certificates the dashboard uses for HTTPS.

| Subcommand | Description |
|------------|-------------|
| `status` | Show the certificate directory and paths |
| `trust` | Install the CA into the system and browser trust stores (may prompt for `sudo`) |
| `regenerate` | Delete the certificates, create new ones and reinstall trust |
| `export-ca` | Print the CA certificate path for manual installation |
