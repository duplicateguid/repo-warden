+++
title = "Install"
description = "Download the arc binary from a release."
icon = "download"
draft = false
toc = true
weight = 110
tags = ["getting-started", "install", "release"]
+++

`arc` is a single binary with the web dashboard built in.

## Requirements

- **Linux.** Release binaries are built for Linux on x86-64 (amd64) only, and the background service uses systemd.
- **Git**, which Arcanum runs for every repository operation.
- **[GitHub CLI](https://cli.github.com)** (`gh`), signed in with `gh auth login`. It downloads the release below, and Arcanum uses it to [update itself](../service/#updates).

## Install a release

Download the binary and its checksum from the [latest release](https://github.com/duplicateguid/repo-warden/releases), verify it, and install it:

```bash
dir=$(mktemp -d)
gh release download --repo duplicateguid/repo-warden -p arc -p SHA256SUMS -D "$dir"
(cd "$dir" && sha256sum -c --ignore-missing SHA256SUMS)
mkdir -p ~/bin
install -m 755 "$dir/arc" ~/bin/arc
```

Keep the binary in a directory you can write to, such as `~/bin`, so that updates do not need `sudo`. If `~/bin` is not on your `PATH`, add this line to `~/.bashrc` and open a new shell:

```bash
export PATH="$HOME/bin:$PATH"
```

Check the installation:

```bash
arc --version
```

For shell completion, see `arc completion --help`.

## Build from source

To build Arcanum yourself, follow the [development setup](../../contributing/setup/) in Contributing.

## Next

[Scan your repositories](../first-run/).
