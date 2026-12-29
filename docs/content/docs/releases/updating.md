+++
title = "Updating"
description = "Keep your Arcanum install on the latest release."
icon = "system_update"
draft = false
toc = true
weight = 491
tags = ["release", "update"]
+++

```bash
arc update
arc update --version 0.23.0
```

- `arc update`: install the latest release
- `arc update --version 0.23.0`: install a specific one, for example to roll back

On Linux, the daemon also checks by itself, about 10 seconds after it starts and then every 24 hours. When it installs a release, the service restarts to run it. Turn this off with [`auto_update`](../../configuration/):

```yaml
auto_update: false
```

On macOS, the daemon neither checks for nor installs updates, and the dashboard cannot start one. Run `arc update`, then stop `arc daemon foreground` and start it again.

Updating needs the [GitHub CLI](https://cli.github.com/) (`gh`) on your `PATH`. Releases are published for Linux on x86-64 and, from 1.10.0, for macOS; see [Platform support](../../getting-started/platform-support/). A download is installed only if its checksum matches the release's `SHA256SUMS`.

See [`arc update`](../../cli-reference/update/) for the command, and the version number in the dashboard for the notes of the release you run.
