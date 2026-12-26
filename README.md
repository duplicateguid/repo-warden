[![ci](https://github.com/duplicateguid/repo-warden/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/duplicateguid/repo-warden/actions/workflows/ci.yaml)

<p align="center">
  <img src="docs/assets/arcanum-logo.png" alt="Arcanum" width="280" />
</p>

<p align="center">
  A CLI tool (<code>arc</code>) and web dashboard for discovering, monitoring, and managing all your cloned git repositories.
</p>

<p align="center">
  <a href="https://github.com/duplicateguid/repo-warden/tree/golem-stats"><img src="https://github.com/duplicateguid/repo-warden/raw/golem-stats/stats.svg" alt="Builds of arcanum in the last 30 days"></a>
</p>

Arcanum keeps every git repository you have cloned in view: which are clean, behind or carrying uncommitted work, what their pull requests and security findings look like, and one place to sync them all. It is a single Go binary with the dashboard embedded, and it needs no database.

- **CLI** (`arc`): scan a directory for repositories, see their status in one table, and pull, refresh or sync all of them at once.
- **Dashboard**: an app-wide Tarot or Ledger style with a choice of colour themes; repository cards, pull requests, clusters, security findings and usage stats, served locally by a background service.
- **Plugins**: extend it with Runes (CLI commands), Cantrips (scripts run from the Ctrl+K palette) and Aspects (dashboard views).

<p align="center">
  <img src="docs/assets/screenshots/repositories.jpg" alt="The Repositories view in the Tarot style: pinned cards on top, a frozen card and cards that are ahead, behind and uncommitted" width="860" />
  <br /><em>Tarot, the default style, with the Arcanum theme</em>
</p>

<p align="center">
  <img src="docs/assets/screenshots/repositories-ledger.jpg" alt="The Repositories view in the Ledger style: the same repositories as wide cards on flat panels" width="860" />
  <br /><em>Ledger, with the Tokyo Night theme</em>
</p>

<p align="center">
  <img src="docs/assets/screenshots/cantrip-palette.jpg" alt="The Ctrl+K cantrip palette listing fleet-wide cantrips" width="425" />
  <img src="docs/assets/screenshots/appearance.jpg" alt="Appearance settings with a live preview and the choice between the Ledger and Tarot styles" width="425" />
</p>

## Install

Download `arc` from the [latest release](https://github.com/duplicateguid/repo-warden/releases/latest) (Linux x64), put it on your `PATH`, then:

```bash
arc scan ~/Git        # discover repositories
arc status            # see everything
arc daemon install    # run the dashboard in the background
```

`arc update` installs later releases. To build from source, see [Getting Started](https://duplicateguid.github.io/repo-warden/docs/getting-started/).

## Documentation

The full documentation is at **[duplicateguid.github.io/repo-warden](https://duplicateguid.github.io/repo-warden/)**.

| Section | What it covers |
|---|---|
| [Getting Started](https://duplicateguid.github.io/repo-warden/docs/getting-started/) | Prerequisites, install, first scan |
| [CLI Reference](https://duplicateguid.github.io/repo-warden/docs/cli-reference/) | Every command and flag |
| [Configuration](https://duplicateguid.github.io/repo-warden/docs/configuration/) | The config file, themes and styles |
| [Plugin System](https://duplicateguid.github.io/repo-warden/docs/plugins/) | Runes, Cantrips and Aspects |
| [API Reference](https://duplicateguid.github.io/repo-warden/docs/api-reference/) | REST endpoints |
| [Architecture](https://duplicateguid.github.io/repo-warden/docs/architecture/) | System design and packages |
| [Remote Access](https://duplicateguid.github.io/repo-warden/docs/remote-access/) | Reaching the dashboard over a hardened SSH tunnel |
| [Releases](https://duplicateguid.github.io/repo-warden/docs/releases/) | How releases are cut and consumed |
| [Contributing](https://duplicateguid.github.io/repo-warden/docs/contributing/) | Development setup and workflow |
| [Architecture Decision Records](https://duplicateguid.github.io/repo-warden/docs/adrs/) | Why it is built the way it is |

## Licence

Arcanum is licensed under Apache-2.0. See [LICENSE](LICENSE). Third-party material is listed in
[ATTRIBUTIONS](projects/arcanum/ATTRIBUTIONS.md).
