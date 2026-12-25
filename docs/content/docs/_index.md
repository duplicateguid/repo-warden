+++
title = "Documentation"
description = "Arcanum — Git Repository Manager documentation."
icon = "home"
draft = false
toc = false
weight = 1
+++

Welcome to the Arcanum documentation. Choose a topic from the sidebar or the table below.

## Overview

Arcanum is a single Go binary that bundles a CLI and an embedded React web dashboard. It shells out to your local `git` binary to discover repos, check their status, and perform operations like pull and branch fast-forward. It can optionally run as a systemd daemon for always-on dashboard access.

| Section | Description |
|---------|-------------|
| [Getting Started](getting-started/) | Prerequisites, installation, and first scan |
| [CLI Reference](cli-reference/) | Complete command reference with examples |
| [API Reference](api-reference/) | REST API endpoints served by the dashboard server |
| [Configuration](configuration/) | Config file schema and environment variables |
| [Architecture](architecture/) | System design, packages, and data flow |
| [Plugins](plugins/) | Runes, Cantrips, and Aspects |
| [Remote Access](remote-access/) | Hardened SSH tunnel access for teammates |
| [Releases](releases/) | Release process, assets, and auto-update |
| [Contributing](contributing/) | Development setup, build system, and conventions |
| [ADRs](adrs/) | Architecture Decision Records |
