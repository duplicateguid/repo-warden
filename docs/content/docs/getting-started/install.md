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

- **Linux** on x86-64, or **macOS** 13 or later on Apple silicon or Intel. The background service needs systemd and is not available on macOS; see [Platform support](../platform-support/). On Windows, use [WSL](https://learn.microsoft.com/windows/wsl/) and follow the Linux steps.
- **Git**, which Arcanum runs for every repository operation.
- **[GitHub CLI](https://cli.github.com)** (`gh`), signed in with `gh auth login`. The commands below download the release with it, and Arcanum uses it to [update](../service/#updates).

## Install a release

Keep the binary in a directory you can write to, such as `~/bin`, so that updates do not need `sudo`.

### Linux

Download the binary and its checksum from the [latest release](https://github.com/duplicateguid/repo-warden/releases), verify it, and install it:

```bash
dir=$(mktemp -d)
gh release download --repo duplicateguid/repo-warden -p arc -p SHA256SUMS -D "$dir"
(cd "$dir" && sha256sum -c --ignore-missing SHA256SUMS) &&
  mkdir -p ~/bin &&
  install -m 755 "$dir/arc" ~/bin/arc
```

If `~/bin` is not on your `PATH`, add this line to `~/.bashrc` and open a new shell:

```bash
export PATH="$HOME/bin:$PATH"
```

### macOS

macOS binaries are published from release 1.10.0. The commands below are for Apple silicon. On an Intel Mac, use `arc-darwin-amd64` in place of `arc-darwin-arm64`.

```bash
asset=arc-darwin-arm64
dir=$(mktemp -d)
gh release download --repo duplicateguid/repo-warden -p "$asset" -p SHA256SUMS -D "$dir"
(cd "$dir" && shasum -a 256 -c --ignore-missing SHA256SUMS) &&
  mkdir -p ~/bin &&
  install -m 755 "$dir/$asset" ~/bin/arc
```

If `~/bin` is not on your `PATH`, add `export PATH="$HOME/bin:$PATH"` to `~/.zshrc` and open a new shell.

The binaries are not notarized. If you download one with a browser instead, macOS marks it as quarantined and can refuse to run it. Download `SHA256SUMS` too, then run these in the download directory to check the file, remove the mark and install it. On an Intel Mac, use `arc-darwin-amd64` in all three places.

```bash
shasum -a 256 -c --ignore-missing SHA256SUMS &&
  mkdir -p ~/bin &&
  install -m 755 arc-darwin-arm64 ~/bin/arc &&
  xattr -d com.apple.quarantine ~/bin/arc
```

`xattr` reports an error if the file has no such mark, which does no harm.

### Check the installation

```bash
arc --version
```

For shell completion, see `arc completion --help`.

## Build from source

To build Arcanum yourself, follow the [development setup](../../contributing/setup/) in Contributing.

## Next

[Scan your repositories](../first-run/).
