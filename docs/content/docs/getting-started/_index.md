+++
title = "Getting Started"
description = "Install Arcanum and manage your first repositories."
icon = "rocket_launch"
draft = false
toc = true
weight = 100
+++

This guide walks you through installing Arcanum and scanning your first repos.

## Prerequisites

Arcanum's build toolchain is pinned in [`mise.toml`](https://github.com/duplicateguid/repo-warden/blob/main/mise.toml) and provisioned with [mise](https://mise.jdx.dev). Install **mise**, **Task**, and **Golem** (with its `semver` plugin) yourself; mise then manages Go, Node, pnpm, and jq at the exact versions below.

```bash
curl https://mise.run | sh    # restart your shell afterwards so mise activates
```

| Tool | Version | Provisioned by | Purpose |
|------|---------|----------------|---------|
| **mise** | latest | you | Toolchain version manager (the one manual prerequisite) |
| **Go** | 1.27.5 | mise | Build the CLI binary |
| **Node.js** | 26 | mise | Build the React frontend |
| **pnpm** | 12 | mise | Node package manager |
| **jq** | 1.8.2 | mise | JSON parsing in retained cantrips |
| **Git** | 2.x | system | Required at runtime — Arcanum shells out to `git` |
| **Task** | latest | you | Task runner for the build workflow |
| **Golem** (`gol`) | latest | you | Local and containerized project builders |
| Golem `semver` plugin | 1.x | you (`gol plugin install semver`) | Version resolution behind `gol repo-version` |

Run `task setup` once after cloning to install the pinned Go/Node/pnpm/jq versions.
`task build-arcanum` does **not** run it for you, so a fresh clone must run
`task setup` first or the build fails on a missing toolchain.

> Arcanum is built and tested on **Linux**. The daemon service and host setup are Linux-only (systemd).
> The official release binary (`arc`) published to GitHub Releases is **Linux/amd64 only**.

## Installation

### From a Release (Linux/amd64)

Each [GitHub release](https://github.com/duplicateguid/repo-warden/releases) carries the
`arc` binary, with the web dashboard embedded, and a `SHA256SUMS` file. Download both
with the [`gh` CLI](https://cli.github.com), verify the checksum, and install:

```bash
dir=$(mktemp -d)
gh release download --repo duplicateguid/repo-warden -p arc -p SHA256SUMS -D "$dir"
(cd "$dir" && sha256sum -c SHA256SUMS)
mkdir -p ~/bin
install -m 755 "$dir/arc" ~/bin/arc
# Ensure ~/bin is on your PATH (add to ~/.bashrc if needed):
#   export PATH="$HOME/bin:$PATH"
```

Git is still required at runtime. See [Releases](../releases/) for how releases are cut.

### From Source (Recommended)

The easiest way to build and install is with the Taskfile:

```bash
git clone git@github.com:duplicateguid/repo-warden.git arcanum
cd arcanum
task setup          # provision the pinned toolchain via mise (first time only)
task build-arcanum  # lint, test and build without replacing the installed arc
```

The build uses Golem's `--local` builders to install frontend dependencies,
lint, test and build the React frontend, then run the Go tests and produce the binary
with the embedded frontend. It leaves any existing `~/bin/arc` untouched. When you are ready to install the new
binary, run the explicit installation step:

```bash
task install-arcanum
```

Installation copies `arc` to `~/bin/` (a user-writable location so the daemon can
self-update from the web UI without `sudo`), generates bash completion at
`~/.config/arcanum/arc.completion`, and adds `~/bin` to your `PATH` and completion
sourcing to your `~/.bashrc`.

After installation, reload your shell:

```bash
source ~/.bashrc
```

> **Build trouble?** Run `task doctor` — it diagnoses common toolchain/environment
> conflicts (a system or nvm Node shadowing mise, a stale `~/.npmrc`, or a
> `node_modules` tree that hangs `pnpm install` after an upgrade) and prints the
> fix for each. See the [Contributing guide](../contributing/#troubleshooting) for details.

To update Arcanum later without rebuilding from source, run:

```bash
arc update
```

### Manual Build

If you don't have the Taskfile runner:

```bash
cd projects/arcanum

# Build frontend (must run first: the Go build embeds its output)
pnpm install --frozen-lockfile
pnpm build

# Build Go binary (frontend is embedded automatically)
go build -o arc .

# Install to a user-writable location so the daemon can self-update
mkdir -p ~/bin
cp arc ~/bin/
# Ensure ~/bin is on your PATH (add to ~/.bashrc if needed):
#   export PATH="$HOME/bin:$PATH"
```

## Quick Start

### 1. Scan for Repositories

Point Arcanum at a directory to recursively discover all git repos:

```bash
arc scan ~/Git
```

Arcanum walks the directory tree looking for `.git/` folders and adds each repo to its tracked list.

### 2. Check Status

See the status of all tracked repos at a glance:

```bash
arc status
```

This produces a styled table showing each repo's branch, status (clean, uncommitted, ahead, behind, diverged), and change counts.

### 3. Pull Everything

Update all tracked repos in one command:

```bash
arc pull --all
```

Or pull a single repo by name:

```bash
arc pull my-project
```

### 4. Launch the Dashboard

Start the web UI and run it in the background:

```bash
arc daemon install
```

This one command sets everything up:
- Generates a TLS certificate and installs its CA into your system **and** browser
  (Firefox/Chromium) trust stores so HTTPS works with no warnings — installing
  `mkcert` automatically if needed. It may prompt **once** for your `sudo` password.
- Installs a systemd **user** service that starts the dashboard automatically, including
  on boot. This needs no `sudo`: the unit lives in `~/.config/systemd/user/` and is managed
  with `systemctl --user`.
- Enables *lingering* (`loginctl enable-linger`) so the service starts at boot and keeps
  running after you log out. Without it a user service only lives as long as your login
  session.

When it finishes, the dashboard opens automatically. It opens at [https://arcanum](https://arcanum) when the [one-time host setup](#reaching-the-bare-httpsarcanum-url) is complete **and** the low port is free to bind; if either is not true, arcanum logs why and opens the configured port instead, e.g. `https://127.0.0.1:8420`, which serves the same dashboard either way. It shows all your repos as cards with live status, branch info, and action buttons. You can search, filter by status (including "Needs Attention" for conflicts/diverged/errors and "Pending PRs" for repos with open pull requests), sort, pin favorites, freeze repos to exclude them from auto-sync (the snowflake button, shown on hover on Ledger cards and always on Tarot cards), drag-and-drop to reorder, and configure settings from the ⚙ Settings button. Ctrl+K (Cmd+K) opens the cantrip palette from anywhere.

A new install uses the **Tarot** skin (paper panels and tall framed cards) with the **Arcanum** colour theme. **Settings → Appearance** switches the skin, under **Style** (Tarot or Ledger, the flat panels with wide cards), and the colour theme; either works with any other. If you are upgrading, you keep your saved style and theme until you change them there; earlier versions saved Ledger and Tokyo Night even if you never chose them ([details](../configuration/#defaults-and-existing-installs)). The search box on the Settings page finds a setting in any section. **List Layout** (`pr_layout`) and **Expanded view**, under **Pull Requests**, are offered for Ledger only.

> **WSL note:** Under WSL, TLS is disabled by default (cross-OS HTTPS trust between
> a Linux server and a Windows browser is impractical), so the dashboard is served
> over HTTP. Set `tls.enabled: true` in `~/.config/arcanum/config.yaml` to override.

Logs are written to `~/.local/state/arcanum/logs/arcanum.log` with automatic in-process rotation at 10 MB (4 gzipped archives kept).

#### Reaching the bare `https://arcanum` URL

A URL with no port implies port 443, and binding a port below 1024 is the one thing an
unprivileged service genuinely cannot do on its own. Arcanum never silently escalates — it
checks the machine on startup and reports what is missing.

If you are working from a clone of the repo, one task does the whole one-time setup and
prompts for your password at most once:

```bash
task host-setup          # apply whatever is missing
task host-setup-check    # report only, change nothing
```

`task dev` runs it automatically, and it is a no-op once the machine is set up. Otherwise,
run the equivalent commands by hand:

```bash
# Make the name resolve (skip if /etc/hosts already has it)
echo '127.0.0.1 arcanum' | sudo tee -a /etc/hosts

# Allow unprivileged processes to bind :80 and above, persistently across reboots
echo 'net.ipv4.ip_unprivileged_port_start=80' | sudo tee /etc/sysctl.d/99-arcanum-privileged-ports.conf
sudo sysctl --system
```

The threshold is `80`, not `443`, because it has to cover both modes in a single one-time
privileged run: the daemon binds `:80` when TLS is disabled and `:443` when it is enabled.

Run those once and the daemon binds its bare port itself from then on, with no further
privileged steps — including after a reboot. The bare bind is still optional and best effort:
if that port is already served by something else, arcanum logs a warning and falls back to the
configured port rather than failing to start. Until setup is done `arcanum` does not resolve at
all, so the dashboard is reached on the listen address and configured port instead, e.g.
`https://127.0.0.1:8420` — which is the URL `arc daemon foreground` prints and opens.

#### Upgrading from an older system-wide install

Earlier versions installed a *system* unit at `/etc/systemd/system/arcanum.service`.
`arc daemon install` migrates that automatically: it disables and stops the old service,
copies your existing log history across, and — once the new user service has answered its own health endpoint — removes the old unit and its logrotate config. If the new service fails to start or does not stay up, the old one is re-enabled and restarted.
Those steps need root, so it uses non-interactive `sudo`. If that is unavailable, the
install stops before starting the new service — and rolls the new unit back out of
systemd's way, so the two can never compete for the same port — and prints the commands
to run yourself. Run them, then re-run `arc daemon install` to finish the migration.

The quickest way to supply the credentials is to warm them first:

```bash
sudo -v          # authenticate once
arc daemon install
```

`task host-setup` does *not* perform this migration for you. It only removes the legacy
unit once the replacement user service is already running, precisely because a running
legacy daemon usually holds the port the user service needs; while the legacy service is
still up it defers to `arc daemon install` and tells you so. Likewise `task dev` skips its
user-service start while a legacy unit survives, so nothing starts a second daemon behind
your back.

By default, the daemon also checks for new Arcanum releases about 10 seconds after startup and then every 24 hours. When it updates itself, connected dashboards show a refresh banner; after refreshing, the new frontend shows a **What's New** dialog. Set `auto_update: false` in `~/.config/arcanum/config.yaml` to disable this behavior.

### 5. Manage the Service

You can manage the service with:

```bash
arc daemon stop       # Stop the service
arc daemon start      # Start the service
arc daemon restart    # Restart after config changes
arc daemon logs -f    # Follow live logs
arc daemon remove     # Uninstall the service entirely
```

> **Tip:** Run `arc daemon foreground` for debugging — it automatically stops the daemon, runs in the foreground (logging to stdout), and restores the daemon when you press `Ctrl+C`.

## What's Next

- [CLI Reference](../cli-reference/) — Full command documentation
- [Configuration](../configuration/) — Customize the config file
- [Architecture](../architecture/) — Understand how Arcanum works
