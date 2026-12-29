[![ci](https://github.com/duplicateguid/repo-warden/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/duplicateguid/repo-warden/actions/workflows/ci.yaml)

<p align="center">
  <img src="docs/assets/arcanum-logo.png" alt="Arcanum" width="280" />
</p>

<p align="center">
  A CLI tool (<code>arc</code>) and web dashboard for discovering, monitoring, and managing all your cloned git repositories.
</p>

https://github.com/user-attachments/assets/4d3093af-b581-473b-b2d2-e481501c6813

<p align="center">
  <a href="https://github.com/duplicateguid/repo-warden/tree/golem-stats"><img src="https://github.com/duplicateguid/repo-warden/raw/golem-stats/stats.svg" alt="Builds of arcanum in the last 30 days"></a>
</p>

Arcanum keeps every git repository you have cloned in view: which are clean, behind or carrying uncommitted work, what their pull requests and security findings look like, and one place to sync them all. It is a single Go binary with the dashboard embedded, and it needs no database.

<p align="center">
  <img src="docs/static/screenshots/repositories.jpg" alt="The Repositories view: pinned repositories first, then cards that are ahead, behind, uncommitted and frozen" width="860" />
</p>

## Install

Download the binary from the [latest release](https://github.com/duplicateguid/repo-warden/releases/latest): `arc` for Linux x64, `arc-darwin-arm64` or `arc-darwin-amd64` for macOS. Make it executable, name it `arc` and put it on your `PATH`, then:

```bash
arc scan ~/Git
arc status
```

`arc scan` discovers the repositories under a directory and `arc status` shows them all. On Linux, `arc daemon install` then runs the dashboard in the background and opens it.

On [macOS](https://duplicateguid.github.io/repo-warden/docs/getting-started/install/#macos), the binaries are not notarized, so remove the quarantine mark from one that a browser downloaded. There is no background service: install mkcert (`brew install mkcert`), run `arc tls trust`, then `arc daemon foreground`. Arcanum does not update itself there; run `arc update`. There is no Windows binary; use WSL. [Platform support](https://duplicateguid.github.io/repo-warden/docs/getting-started/platform-support/) lists what works where.

[Getting Started](https://duplicateguid.github.io/repo-warden/docs/getting-started/) walks through each step, and [Contributing](https://duplicateguid.github.io/repo-warden/docs/contributing/setup/) covers building from source.

## What you can do

- **See and sync from the terminal**: `arc status` shows every repository in one table; `arc pull`, `arc refresh` and `arc sync` update them one at a time or all at once. `arc update` installs later releases.
- **Work from the dashboard**: repository cards, a page per repository with a terminal and security scans, pull requests, clusters, plugins and usage stats. It comes in a Tarot or a Ledger style with a choice of colour themes.
- **Follow your agent sessions**: Familiars shows your live Claude Code sessions and the worktrees they are in, which are waiting for you, and which work is at risk or ready to prune.
- **Extend it**: Runes add `arc` commands, Cantrips are scripts run from the Ctrl+K palette, and Aspects add dashboard views.

## Documentation

The full documentation is at **[duplicateguid.github.io/repo-warden](https://duplicateguid.github.io/repo-warden/)**.

| Section | What it covers |
|---|---|
| [Getting Started](https://duplicateguid.github.io/repo-warden/docs/getting-started/) | Install, first run, opening the dashboard |
| [Dashboard](https://duplicateguid.github.io/repo-warden/docs/dashboard/) | Every view and what you can do in it |
| [CLI Reference](https://duplicateguid.github.io/repo-warden/docs/cli-reference/) | Every command and flag |
| [Configuration](https://duplicateguid.github.io/repo-warden/docs/configuration/) | The config file, themes and styles |
| [Plugins](https://duplicateguid.github.io/repo-warden/docs/plugins/) | Runes, Cantrips, Aspects and Familiars |
| [AI Integrations](https://duplicateguid.github.io/repo-warden/docs/ai-integrations/) | Familiars, Fix CVEs and card label suggestions |
| [API Reference](https://duplicateguid.github.io/repo-warden/docs/api-reference/) | REST endpoints |
| [Architecture Decision Records](https://duplicateguid.github.io/repo-warden/docs/adrs/) | Why it is built the way it is, with a short map of the code |
| [Releases](https://duplicateguid.github.io/repo-warden/docs/releases/) | Updating and publishing |
| [Contributing](https://duplicateguid.github.io/repo-warden/docs/contributing/) | Development setup and workflow |

## Licence

Arcanum is licensed under Apache-2.0. See [LICENSE](LICENSE). Third-party material is listed in
[ATTRIBUTIONS](projects/arcanum/ATTRIBUTIONS.md).
