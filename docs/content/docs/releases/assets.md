+++
title = "Release assets"
description = "The files each release contains."
icon = "inventory_2"
draft = false
toc = true
weight = 492
tags = ["release", "install"]
+++

| Asset | Description |
|-------|-------------|
| `arc` | Linux/amd64 binary with the web dashboard embedded |
| `SHA256SUMS` | Checksum of `arc`, in `sha256sum` format |

No other platforms are published.

`arc update` and the daemon's check download both assets by name, so the names must stay exactly as above and `SHA256SUMS` must list `arc`.
