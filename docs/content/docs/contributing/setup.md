+++
title = "Setup"
description = "Toolchain, first build and running from source."
icon = "build"
draft = false
toc = true
weight = 510
tags = ["contributing", "build", "mise"]
+++

## Prerequisites

The build toolchain is pinned in [`mise.toml`](https://github.com/duplicateguid/repo-warden/blob/main/mise.toml) and provisioned by [mise](https://mise.jdx.dev). Install mise, Task, and Golem (with its `semver` plugin) yourself; mise then manages Go, Node, pnpm, and jq at the exact pinned versions:

```bash
curl https://mise.run | sh    # then restart your shell so mise activates
```

| Tool | Version | Provisioned by |
|------|---------|----------------|
| mise | latest | you |
| Go | 1.27.5 | mise |
| Node.js | 26 | mise |
| pnpm | 12 | mise |
| jq | 1.8.2 | mise |
| Git | 2.x | system |
| [Task](https://taskfile.dev/) | latest | you |
| [Golem](https://github.com/duplicateguid/golem) (`gol`) | latest | you |
| Golem `semver` plugin | 1.x | you (`gol plugin install semver`) |

## Clone and Build

```bash
git clone git@github.com:duplicateguid/repo-warden.git arcanum
cd arcanum
task setup          # provision the pinned toolchain via mise (first time only)
task build-arcanum  # lint, test and build without replacing the installed arc
```

**`task setup` must be run once after cloning; the build does not run it for you.** Only `reset-frontend` depends on `setup`. The setup task trusts the repo `mise.toml`, installs the pinned tool versions, and runs a quick environment check (see [Troubleshooting](../troubleshooting/)).

`task host-setup` *does* run automatically as part of `task dev`. It is the only step that can ask for your password, and only the first time on a given machine. It runs at the *end* of `task dev`, after the build has succeeded and the user service is up, so nothing privileged happens on the back of a build that failed.

## Frontend Hot Reload

For iterating on the web dashboard, run the Go backend and Vite dev server separately. On a fresh clone, run `task build-arcanum` (or `pnpm install && pnpm build` in `projects/arcanum`) first: the Go code embeds `internal/server/dist` and does not compile without it.

```bash
# Terminal 1: Go backend (API on :8420)
cd projects/arcanum
go run . daemon foreground

# Terminal 2: Vite dev server (UI on :5173, proxies /api to https://localhost:8420)
cd projects/arcanum
pnpm dev
```

Open [http://localhost:5173](http://localhost:5173) for live-reloading frontend development.

`daemon foreground` stops the installed Arcanum service, if it is running, and starts it again when you press Ctrl+C. The dev server's proxy expects HTTPS, so under WSL set `tls.enabled: true` first.

The dev server forwards only `/api`, and the page it serves carries no auth token, so authenticated API calls, the terminal and live notifications do not work at `:5173`. Use the dashboard served by the daemon to check those.

The daemon does not trust the dev server's origin by default. If a page on the dev server calls the daemon directly (cross-origin), start the backend with the origin allowed:

```bash
ARCANUM_DEV_ORIGIN=http://localhost:5173 go run . daemon foreground
```

While it is set, whatever is served at that origin can read the auth token and open a terminal.

## Backend Only

For CLI-only changes, you can skip rebuilding the frontend, provided `internal/server/dist` already exists from an earlier build:

```bash
cd projects/arcanum
go run . status    # Run directly
go run . scan ~/Git
```

## Repository Structure

```
.
├── projects/arcanum/   # The application: Go CLI and server, React dashboard
├── plugins/            # aspects/, cantrips/, runes/
├── docs/               # Hugo documentation site (this site)
├── scripts/            # Host setup, environment checks and other helpers
├── AGENTS.md           # Instructions for coding agents, with a map of the code
├── codex.yaml          # Plugin registry
├── mise.toml           # Pinned toolchain
├── taskfile.yml        # Build tasks
└── version.yaml        # Semantic version
```
