+++
title = "arc update"
description = "Update arcanum to the latest or a specific release."
icon = "system_update_alt"
draft = false
toc = true
weight = 340
+++

## `arc update [--version X.Y.Z]`

Force-update arcanum to the latest GitHub release, or install a specific release with `--version`.

```bash
# Install the latest release
arc update

# Install a specific release
arc update --version 0.69.1
```

**How it works:** Arcanum checks GitHub Releases for `duplicateguid/repo-warden`, downloads the release's `arc` and `SHA256SUMS` assets, verifies the checksum, replaces the currently installed executable, and re-runs the command with the updated binary.

**Behavior:**
- Without `--version`, installs the newest available release if one is newer than the current binary
- With `--version`, force-installs that exact release (useful for pinning or rollback)
- If Arcanum is already current, it prints `Already up to date`
- Arcanum is best installed in a user-writable location (`task install-arcanum` installs to `~/bin`) so the daemon can self-update from the web UI without elevated privileges
- The download is staged to a temporary directory and only swapped in after it succeeds, so a failed download (e.g. a network error or `gh` failure) leaves the existing binary untouched rather than removing it; the failure is surfaced with the underlying `gh` error rather than a bare exit code
- If `arc` is installed in a protected location such as `/usr/local/bin`, the updater falls back to `sudo -n`, running `install` to write `arc.new` beside it, `mv` to move that into place, and `rm` to delete `arc.new` if either step fails; because the daemon runs without a terminal, this only succeeds with passwordless sudo for all three commands (a sudoers rule that allows only `install` is not enough), otherwise it reports that you should run `sudo arc update` from a terminal

**Requirements:** The `gh` CLI must be installed so Arcanum can query and download GitHub releases.

**Release assets:** [Releases](../../releases/) publish `arc` for Linux/amd64 only. On any other platform the updater refuses to update and leaves the installed binary in place. Before installing, Arcanum checks the SHA-256 of the downloaded `arc` against the release's `SHA256SUMS`, and refuses to install if that file is missing, does not list `arc`, lists it more than once, or does not match. Builds that report the version `dev` skip updates.

| Flag | Description |
|------|-------------|
| `--version` | Install a specific version such as `0.69.1` |
