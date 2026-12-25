[![ci](https://github.com/duplicateguid/repo-warden/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/duplicateguid/repo-warden/actions/workflows/ci.yaml)

<p align="center">
  <img src="docs/assets/arcanum-logo.png" alt="Arcanum" width="280" />
</p>

<h1 align="center">Arcanum</h1>

<p align="center">
  A CLI tool (<code>arc</code>) and web dashboard for discovering, monitoring, and managing all your cloned git repositories.
</p>

<p align="center">
  <a href="https://github.com/duplicateguid/repo-warden/tree/golem-stats"><img src="https://github.com/duplicateguid/repo-warden/raw/golem-stats/stats.svg" alt="Builds of arcanum in the last 30 days"></a>
</p>

## Features

- **`arc scan <path>`** — Recursively discover git repos under a directory
- **`arc status`** — Styled table showing branch, status, ahead/behind for all tracked repos
- **`arc pull --all`** — Pull every tracked repo in one command
- **`arc refresh`** — Fetch all remotes and fast-forward eligible branches
- **`arc sync --all`** — Context-aware sync: fast-forward, clean up merged branches, or rebase and push task branches
- **`arc pr [repo-name]`**, **`arc amend`**, **`arc ssh`** — PR status, amend-and-force-push, and switching `origin` from HTTPS to SSH
- **`arc daemon install`** — Set up trusted HTTPS and run the React web dashboard at [arcanum](https://arcanum) as a systemd background service
- **`arc daemon foreground`** — Run the dashboard in the foreground for manual testing
- **Dashboard** — Repo cards in Ledger or Tarot style, pull requests, clusters, security findings, usage stats, seven themes, and a Ctrl+K cantrip palette
- **Plugin System** — Extend with Runes (CLI), Cantrips (scripts), and Aspects (dashboard widgets)

Single Go binary. Embedded frontend. No databases.

## Quick Start

```bash
git clone git@github.com:duplicateguid/repo-warden.git
cd repo-warden
task setup            # Provision the pinned toolchain (go, node, pnpm, jq) via mise
task build-arcanum    # Lint, test and build without replacing the installed arc
task install-arcanum  # Run only when ready to install arc to ~/bin
arc scan ~/Git        # Discover repos
arc status            # See everything
arc daemon install    # Set up HTTPS + run dashboard in background
```

### Prerequisites

The toolchain (Go, Node, pnpm, jq) is pinned in [`mise.toml`](mise.toml) and provisioned by [mise](https://mise.jdx.dev). Install mise, [Task](https://taskfile.dev), and [Golem](https://github.com/duplicateguid/golem) (`gol`) with its `semver` plugin (`gol plugin install semver`) yourself; mise manages the rest:

```bash
curl https://mise.run | sh    # then restart your shell so `mise` activates
```

Run `task setup` once after cloning to trust the repo config and install the pinned versions. [Task](https://taskfile.dev) must also be on your `PATH` to use the Taskfile workflows.

## Releases

Prebuilt Linux/amd64 binaries are published to [GitHub Releases](https://github.com/duplicateguid/repo-warden/releases) as `arc`, alongside `SHA256SUMS`, and `arc update` installs the latest one. A `version.yaml` bump merged to `main` publishes a release. See [Releases](docs/content/docs/releases/_index.md).

## Documentation

Full docs at [projects/arcanum/README.md](projects/arcanum/README.md) or build the Hugo docs site:

```bash
cd docs && hugo server
```

> A docs build needs the **extended** Hugo binary (`hugo_extended_*`); without it the theme's SCSS
> cannot be transpiled and rendering `head.html` fails. Each build also regenerates
> `docs/assets/jsconfig.json`, which is git-ignored.

| Section | Description |
|---------|-------------|
| [Getting Started](docs/content/docs/getting-started) | Prerequisites, install, first scan |
| [CLI Reference](docs/content/docs/cli-reference) | All commands and flags |
| [API Reference](docs/content/docs/api-reference) | REST endpoints |
| [Configuration](docs/content/docs/configuration) | Config file and options |
| [Architecture](docs/content/docs/architecture) | System design and packages |
| [Plugins](docs/content/docs/plugins) | Runes, Cantrips, Aspects |
| [Remote Access](docs/content/docs/remote-access) | Hardened SSH tunnel for teammates |
| [ADRs](docs/content/docs/adrs) | Architecture Decision Records |
| [Releases](docs/content/docs/releases) | How releases are cut and consumed |
| [Contributing](docs/content/docs/contributing) | Dev setup and workflow |

## Licence

Arcanum is licensed under Apache-2.0. See [LICENSE](LICENSE). Third-party material is listed in
[ATTRIBUTIONS](projects/arcanum/ATTRIBUTIONS.md).
