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
| `arc-darwin-arm64` | macOS binary for Apple silicon |
| `arc-darwin-amd64` | macOS binary for Intel |
| `SHA256SUMS` | Checksums of the binaries, in `sha256sum` format |

Releases before 1.10.0 hold only `arc` and `SHA256SUMS`. No Windows binary is published. The macOS binaries are not notarized; see [Platform support](../../getting-started/platform-support/).

`arc update` downloads `SHA256SUMS` and the binary for the machine by name, so the names must stay exactly as above and `SHA256SUMS` must list each binary. The daemon's own check does the same, on Linux only.
