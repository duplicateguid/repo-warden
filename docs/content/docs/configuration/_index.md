+++
title = "Configuration"
description = "Config file schema, options, and environment variables."
icon = "settings"
draft = false
toc = true
weight = 400
+++

Arcanum stores its configuration in a YAML file and supports environment variable overrides for the config path.

## Config File Location

The config file is created automatically on first use:

```
~/.config/arcanum/config.yaml
```

This follows the [XDG Base Directory Specification](https://specifications.freedesktop.org/basedir-spec/latest/). If `XDG_CONFIG_HOME` is set, Arcanum uses `$XDG_CONFIG_HOME/arcanum/config.yaml` instead.

Arcanum saves the file atomically, by writing a temporary file and renaming it over the old one. A running daemon ignores a blank `config.yaml`, such as one caught while an editor is rewriting it, and keeps its current settings.

## Full Schema

```yaml
# Tracked git repositories.
# Managed by `arc scan` — you can also edit manually.
repos:
  - path: /home/user/Git/project-alpha
    ecosystems: [golem]        # detected; optional
  - path: /home/user/Git/project-beta
  - /home/user/work/api-service  # a plain path is also accepted

# Directories that `arc scan` has been pointed at.
# Stored for reference; not re-scanned automatically.
scan_roots:
  - /home/user/Git
  - /home/user/work

# Repository IDs that are pinned to the top of the dashboard.
# Managed by the web UI pin toggle.
pinned_repos:
  - home-user-Git-project-alpha

# Repository IDs excluded from auto-sync and "Sync all".
auto_sync_excluded_repos:
  - home-user-Git-project-beta

# Port for the web dashboard (the dashboard server).
server_port: 8420

# Address the dashboard server binds to.
listen_address: 127.0.0.1

# Extra browser origins trusted with the API and terminal.
allowed_origins: []

# HTTPS. Leave `enabled` unset for HTTPS (HTTP under WSL).
tls:
  enabled:                     # true | false (see `tls` below)
  cert_file: ""
  key_file: ""

# Auto-refresh interval in minutes (0 = disabled).
# When the dashboard server is running, it smart-syncs every tracked repo
# (like `arc sync --all`, which can rebase and push) at this interval.
refresh_interval: 30

# Enable automatic binary updates (default: true).
# When running as a systemd daemon, Arcanum checks for updates
# about 10 seconds after startup and then every 24 hours.
auto_update: true

# Terminal emulator to open when clicking "Terminal" on a repo card.
# Falls back to "ghostty" if not set.
terminal_emulator: ghostty

# Dashboard theme, written when you pick one in Settings → Appearance.
theme: arcanum

# Cluster health polling interval in seconds (0 = off).
cluster_poll_interval: 300

# Zellij session reaper. 0 or a negative value disables it.
zellij_reap_interval_minutes: 5
zellij_reap_min_age_minutes: 2

# Days after its last commit before a worktree with unpushed or uncommitted
# work and no live agent session counts as at risk.
worktree_stale_after_days: 7
# Let the scheduled sync and `arc sync` remove landed and orphaned worktrees.
worktree_auto_prune: false

# Seconds between reads of the live agent sessions.
familiar_poll_interval: 3

# Cross-repo Pull Requests page.
pr_cache_ttl_minutes: 120
pr_expanded_view: false

# Your own cantrips, keyed by name.
cantrips:
  outdated:
    description: List outdated Go modules
    run: go list -u -m all
    scope: single

# Plugin registry used by `arc codex`. Empty uses the embedded index.
codex:
  source: ""

# PR badge display preferences.
# Controls which optional fields appear in the PR footer on repo cards.
# All fields default to true.
pr_display:
  review_decision: true
  ci_status: true
  diff_stats: true
  age: true
  target_branch: true
  draft: true

# Layout for the cross-repo Pull Requests page.
# One of: current, a, b, c. Defaults to "current".
pr_layout: current

# Maximum size (in MB) for per-repo session history files.
# Terminal and Golem output is persisted per repo; older entries
# are compacted then dropped when this limit is reached.
# Set to 0 to disable session persistence.
max_session_size_mb: 2.0

# Font family + size for the three configurable typographic surfaces.
# Managed from Settings → Appearance. Font values are catalog ids; sizes
# are in pixels. Omit any field to fall back to its default.
appearance:
  ui_font: inter             # general UI (sans) font id; Inter ships with arcanum
  ui_font_size: 16           # 12–20
  code_font: jetbrains-mono  # code & log output (monospace) font id
  code_font_size: 13         # 10–18
  terminal_font: jetbrains-mono  # integrated terminal font id
  terminal_font_size: 13     # 10–20
  sidebar_icon_size: small   # floating sidebar icon scale: small | medium | large
  workspace_width: comfortable # content panel width: compact | comfortable | wide | extra-wide
  density: comfortable       # list/grid spacing density: comfortable | compact
  show_version: true         # show the resolved repo version on repo cards
  skin: tarot                # overall look: ledger | tarot
  card_font: im-fell         # Tarot card title font id (im-fell = bundled IM Fell English)
  card_font_size: 18         # 14–26; sets the name, the label scales with it
  label_custom: true         # Tarot card label source 1: typed by you
  label_ai: true             # source 2: suggested by the AI CLI
  label_state: true          # source 3: the title that follows git state
  background_glyphs: auto    # background glyph set: auto | classic | arcane

# Tarot card labels, keyed by repository path. Written by the dashboard.
repo_labels:
  /home/you/Git/arcanum:
    custom: the watcher      # typed by you; wins when set
    suggested: The Builder  # last suggestion from the AI CLI

# AI coding CLI arcanum drives (Security → Fix CVEs, card label suggestions).
agent_cli: claude          # claude | copilot

# Per-CLI model. Only the section for the selected agent_cli is used.
claude:
  model: default           # default (CLI's own choice) | opus | sonnet | haiku | full model id
copilot:
  model: claude-opus-5     # model arcanum passes to the Copilot CLI

# Notification delivery preferences.
# Managed from Settings → Notifications.
# See the `notification_preferences` section below for the full shape.
notification_preferences:
  enabled: true
  categories:
    refresh:   { enabled: true, min_severity: info, include_success: true, desktop: false }
    security:  { enabled: true, min_severity: info, include_success: true, desktop: true }
    command:   { enabled: true, min_severity: info, include_success: true, desktop: false }
    system:    { enabled: true, min_severity: info, include_success: true, desktop: false }
  muted_types: []
  digest:
    enabled: true
    window: 2m
    break_out_errors: true
    include_desktop: true
  desktop_when_hidden: true
  collapse_repeats: true
```

## Searching Settings

The search box in the header of the Settings page (**Search settings…**) filters every section at once. It matches any part of a setting's label, description or section title, ignoring case. Matches are listed under their section titles, and clearing the box returns to the section you were on.

## Options Reference

### `repos`

| Field | Type | Default |
|-------|------|---------|
| `repos` | `object[]` | `[]` |

An ordered list of tracked git repositories. Each entry has a `path` (the root of a git working tree, the directory containing `.git/`) and optionally the detected `ecosystems` and `ecosystem_paths`. A plain path string is also accepted.

Repos are added by `arc scan <path>` and can be removed by editing the config file directly. Duplicate paths are automatically deduplicated.

### `scan_roots`

| Field | Type | Default |
|-------|------|---------|
| `scan_roots` | `string[]` | `[]` |

Directories that have been scanned. Stored as metadata — Arcanum does not automatically re-scan these on startup. Use the web dashboard's scan dialog or `arc scan` to re-scan.

### `server_port`

| Field | Type | Default |
|-------|------|---------|
| `server_port` | `int` | `8420` |

The port used by the dashboard server for the web dashboard and REST API. Can be overridden at runtime with the `--port` / `-p` flag:

```bash
arc daemon foreground -p 9090
```

### `listen_address` and `allowed_origins`

| Field | Type | Default |
|-------|------|---------|
| `listen_address` | `string` | `"127.0.0.1"` |
| `allowed_origins` | `string[]` | `[]` |

`listen_address` is the address the server binds to; keep the loopback default and use [Remote Access](../remote-access/) to reach it from elsewhere. The daemon prints a warning at startup when the address is not loopback.

`allowed_origins` lists extra browser origins, such as `https://dash.example.com`. A listed origin is trusted completely: it can read the auth token and open a terminal. Empty entries and `null` are ignored with a startup warning, because any web page can send the `null` origin.

The dashboard page itself contains the auth token and is served without authentication, so any local process or user that can reach the port can get it. Do not run Arcanum on a shared multi-user machine.

The daemon also checks where each request is addressed and where it comes from:

- **Host header** (every request). Allowed: `localhost`, loopback IP addresses, `arcanum` (on the conditions below), the configured `listen_address` (any IP address when it is a wildcard such as `0.0.0.0`) and the hosts of `allowed_origins`. Ports are ignored. Anything else gets `421`.
- **WebSocket Origin** (`/ws/*`). Allowed: no `Origin` header, the same origin as the request, an entry in `allowed_origins`, or the development origin. Anything else gets `403`. "Same origin" includes the scheme, so a TLS-terminating proxy in front of a plain-HTTP daemon must have its `https://` origin listed in `allowed_origins`.

The bare host `arcanum` is accepted over TLS. Over plain HTTP it is accepted only when `/etc/hosts` contains `127.0.0.1 arcanum` and the daemon is not running under WSL; otherwise list the origin with its port, such as `http://arcanum:8420`, in `allowed_origins`. The hosts file is read at startup, so restart the daemon after adding the entry.

The development origin is off by default. Setting the `ARCANUM_DEV_ORIGIN` environment variable when the daemon starts allows that one origin, for example `http://localhost:5173` for the Vite dev server.

### `tls`

| Field | Type | Default |
|-------|------|---------|
| `tls.enabled` | `bool` | unset (HTTPS; HTTP under WSL) |
| `tls.cert_file` | `string` | `""` (generated certificate) |
| `tls.key_file` | `string` | `""` (generated key) |

`enabled: false` serves HTTP and `enabled: true` serves HTTPS, on every platform. See [Terminal System → TLS](../architecture/terminal-system/#tls--https).

### `theme`

| Field | Type | Default | Range |
|-------|------|---------|-------|
| `theme` | `string` | `"arcanum"` | `tokyo-night`, `neon-arcana`, `ember-obsidian`, `synthwave`, `rose-pine`, `arcanum`, `obligatory-light` |

The dashboard saves the theme chosen in **Settings → Appearance** here; each browser also remembers its own choice and uses that on load. The default is the theme the default [skin](#appearance) ships with. A theme already in the file is kept, and any skin works with any theme.

### `cluster_poll_interval`, `zellij_reap_*` and Pull Requests settings

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `cluster_poll_interval` | `int` | `300` | Seconds between cluster health polls; `0` turns polling off |
| `zellij_reap_interval_minutes` | `int` | `5` | How often abandoned Zellij sessions are swept; `0` or negative disables |
| `zellij_reap_min_age_minutes` | `int` | `2` | Minimum age before an orphaned session is reaped |
| `pr_cache_ttl_minutes` | `int` | `120` | How long the cross-repo PR list is cached |
| `pr_expanded_view` | `bool` | `false` | Show expanded PR rows |

### `cantrips`

A map of name to cantrip. Each has `description`, `run` (the script) and `scope` (`all` or `single`), and optionally `group`, `output` (`silent` or `terminal`), `trigger`, `ecosystem`, `condition`, `reason`, `confirm`, `detach` and `repos` (a glob on repo names). A user cantrip with the same name as a built-in one replaces it. Manage them with `arc cantrip` or in the Codex.

### `codex`

`codex.source` is the GitHub `owner/repo` whose `codex.yaml` `arc codex` reads from the `main` branch. It is empty by default, which uses the index embedded in the binary. The dashboard always uses the embedded index.

### `refresh_interval`

| Field | Type | Default |
|-------|------|---------|
| `refresh_interval` | `int` | `30` |

How often (in minutes) the dashboard server smart-syncs every tracked repository. It is on by default. Set to `0` to disable it.

The scheduler runs inside the web dashboard server (`arc daemon foreground` or the systemd daemon). Each run does what [`arc sync --all`](../cli-reference/sync/) does, not just a fetch: it stashes uncommitted changes, fast-forwards the default branch, rebases a checked-out task branch onto the default branch and pushes it with `--force-with-lease`, and removes a checked-out branch whose remote was deleted after merging. To keep a repository out of it, add it to [`auto_sync_excluded_repos`](#auto_sync_excluded_repos).

```yaml
# Refresh every 15 minutes
refresh_interval: 15

# Disable auto-refresh
refresh_interval: 0
```

### `worktree_auto_prune`

| Field | Type | Default |
|-------|------|---------|
| `worktree_auto_prune` | `bool` | `false` |

When on, the scheduled auto-sync (see `refresh_interval`; with `0` there is none) and [`arc sync`]({{< relref "/docs/cli-reference/sync" >}}) remove each successfully synced repository's landed and orphaned worktrees afterwards, by the same rules as the [prune]({{< relref "/docs/plugins/familiars" >}}#what-prune-keeps) on the dashboard. Parked worktrees are never removed. **A removed worktree takes its git-ignored files (build output, a local `.env`) with it.** It is also the **Remove stale worktrees automatically** toggle in Settings.

### `worktree_stale_after_days`

| Field | Type | Default |
|-------|------|---------|
| `worktree_stale_after_days` | `int` | `7` |

How many days after its last commit a [worktree]({{< relref "/docs/plugins/familiars" >}}#worktree-states) with no live agent session, and with unpushed or uncommitted work, is classified as at risk instead of parked. A value of `0` or less uses the default. It is read from the config file only; `PUT /api/config` ignores it.

### `familiar_poll_interval`

| Field | Type | Default |
|-------|------|---------|
| `familiar_poll_interval` | `int` | `3` |

How often, in seconds, the daemon reads the live Claude Code sessions from `~/.claude/sessions` to publish `familiar_changed` and `session_waiting` (see [Familiars](../api-reference/#familiars)). Reading them runs no git. A value of `0` or less uses the default. It is read from the config file only, and `PUT /api/config` ignores it. The polling itself does not re-read the file: an edit applies without a restart once the daemon next reads it, for example when the dashboard lists the repositories.

### `auto_update`

| Field | Type | Default |
|-------|------|---------|
| `auto_update` | `bool` | `true` |

Controls Arcanum's automatic self-update checks. When enabled, the daemon checks for a newer GitHub release shortly after startup and then every 24 hours.

Set this to `false` if you do not want Arcanum to replace its own binary automatically. This disables background auto-updates, but you can still run `arc update` manually.

Releases ship a Linux/amd64 binary only. On any other platform the updater refuses to update and leaves the installed binary in place.

When an update is applied while the dashboard is open, connected browsers receive a notification, show a refresh banner, and then show a **What's New** dialog after the page reloads.

```yaml
auto_update: false
```

### `pinned_repos`

| Field | Type | Default |
|-------|------|---------|
| `pinned_repos` | `string[]` | `[]` |

A list of repository IDs that are pinned to the top of the web dashboard. Managed by clicking the pin toggle on repo cards in the UI. IDs are deterministic strings derived from the absolute path (e.g., `home-user-Git-my-project`).

### `auto_sync_excluded_repos`

| Field | Type | Default |
|-------|------|---------|
| `auto_sync_excluded_repos` | `string[]` | `[]` |

A list of repository IDs (same format as `pinned_repos`) that are frozen: the scheduled auto-sync and the manual "Sync all" skip them and report them as skipped with the detail `excluded from auto-sync`. Syncing a single repo explicitly still works. Saved through the config API like `pinned_repos`.
Managed by clicking the snowflake icon on a repo card (on Ledger cards it appears on hover). Frozen Ledger cards show a dashed cyan border, a hatched background and a **❄ FROZEN** tab; Tarot cards are iced over. Click the snowflake again to resume auto-sync.

### `terminal_emulator`

| Field | Type | Default |
|-------|------|---------|
| `terminal_emulator` | `string` | `"ghostty"` |

The terminal emulator to launch when opening a terminal from the web dashboard: on a repo card, in a worktree, or to resume an agent session. Set this to the command name of your preferred terminal (e.g., `kitty`, `alacritty`, `ghostty`).

Arcanum always opens a new window, and never uses Zellij for it. The emulator is started in the directory to open, with `--working-directory=<directory>`, and with `-e <command> <arguments>` when it resumes a session. It must accept those options.

When Arcanum runs as a systemd service, the emulator is started through `systemd-run --user --scope`, so restarting or updating Arcanum does not close its windows. Without `systemd-run` it is started directly, and the windows close with the service.

```yaml
terminal_emulator: kitty
```

### `pr_display`

| Field | Type | Default |
|-------|------|---------|
| `pr_display` | `object` | *(all fields `true`)* |

Controls which optional fields appear in the PR badge footer on repo cards. Each sub-field is a boolean toggle. The PR number is always shown regardless of these settings.

These can also be configured from **Settings → Pull Requests** in the web dashboard, which includes a live preview of the badge.

| Sub-field | Type | Default | Description |
|-----------|------|---------|-------------|
| `review_decision` | `bool` | `true` | Show review status (✓ Approved, ✗ Changes, ⏳ Review) |
| `ci_status` | `bool` | `true` | Show CI status dot (green/red/pulsing amber) |
| `diff_stats` | `bool` | `true` | Show lines added/removed (+42 −18) |
| `age` | `bool` | `true` | Show time since PR was opened (3d ago) |
| `target_branch` | `bool` | `true` | Show the base branch (→ main) |
| `draft` | `bool` | `true` | Show a pencil icon for draft PRs |

```yaml
pr_display:
  review_decision: true
  ci_status: true
  diff_stats: true
  age: true
  target_branch: false   # hide target branch to save space
  draft: true
```

### `pr_layout`

| Field | Type | Default |
|-------|------|---------|
| `pr_layout` | `string` | `current` |

Selects how pull requests are arranged on the cross-repo **Pull Requests** page. The `pr_display` toggles and the expanded-view snippet (`pr_expanded_view`) apply to every Ledger layout. Unknown values fall back to `current`.

The layouts apply to the Ledger skin. The Tarot skin ignores `pr_layout`, so Settings hides **List Layout** and **Expanded view** under it, and lists one pull request per line, with state filters and a choice of grouping (mine and theirs, repository or state). The state is Draft, Checks failing, Changes requested, Ready to merge (approved and checks passing) or otherwise Awaiting review. There, the `pr_display` toggles hide columns and `pr_expanded_view` has no effect.

| Value | Name | Description |
|-------|------|-------------|
| `current` | Current | Today's layout — all metadata packed into one compact pill. |
| `a` | Refined List | Same density with a fixed hierarchy; a labeled CI pill leads each metadata row. |
| `b` | Cards | Each PR is a card with a CI-colored accent and more breathing room (lower density). |
| `c` | Status Grid | Aligned columns so a whole column of CI statuses can be scanned at a glance. |

This can also be chosen from **Settings → Pull Requests** in the web dashboard.

```yaml
pr_layout: c   # status-forward grid
```

### `max_session_size_mb`

| Field | Type | Default |
|-------|------|---------|
| `max_session_size_mb` | `float` | `2.0` |

Maximum size in megabytes for each repo's session history file. Output of commands run from the dashboard (such as on the Golem tab) is persisted to `~/.config/arcanum/sessions/<repo-id>.json` and restored when you reopen a repo.

When the file exceeds this limit, Arcanum applies two-phase trimming:

1. **Compact** — older entries keep their metadata (command, exit code, duration) but output lines are dropped and the entry is marked as trimmed.
2. **Drop** — if still over the limit, the oldest compacted entries are removed. The 5 most recent entries are always protected.

Set to `0` to disable session persistence. The value can also be changed from **Settings** in the web dashboard; it is saved to this file and applies without restarting the daemon. A history file that is already over a new limit is trimmed the next time output is added to it.

```yaml
max_session_size_mb: 5.0   # 5 MB per repo
```

### `appearance`

| Field | Type | Default | Range |
|-------|------|---------|-------|
| `appearance.ui_font` | `string` | `"inter"` | — |
| `appearance.ui_font_size` | `int` | `16` | 12–20 |
| `appearance.code_font` | `string` | `"jetbrains-mono"` | — |
| `appearance.code_font_size` | `int` | `13` | 10–18 |
| `appearance.terminal_font` | `string` | `"jetbrains-mono"` | — |
| `appearance.terminal_font_size` | `int` | `13` | 10–20 |
| `appearance.sidebar_icon_size` | `string` | `"small"` | `small` \| `medium` \| `large` |
| `appearance.workspace_width` | `string` | `"comfortable"` | `compact` \| `comfortable` \| `wide` \| `extra-wide` |
| `appearance.density` | `string` | `"comfortable"` | `comfortable` \| `compact` |
| `appearance.show_version` | `bool` | `true` | — |
| `appearance.skin` | `string` | `"tarot"` | a skin id; the dashboard has `ledger` and `tarot` |
| `appearance.card_font` | `string` | `"im-fell"` | — |
| `appearance.card_font_size` | `int` | `18` | 14–26 |
| `appearance.label_custom` | `bool` | `true` | — |
| `appearance.label_ai` | `bool` | `true` | — |
| `appearance.label_state` | `bool` | `true` | — |
| `appearance.background_glyphs` | `string` | `"auto"` | `auto` \| `classic` \| `arcane` |

Font family and size for the three independently-configurable typographic surfaces, managed from **Settings → Appearance**:

- **Interface** (`ui_*`) — general UI (sans) text; drives the root `--font-size`.
- **Code & Output** (`code_*`) — monospace log and command output panes.
- **Terminal** (`terminal_*`) — the integrated xterm.js terminal.

`skin` is the overall look of the dashboard, separate from the colour `theme`. It replaces the older `card_style` key, which is still read: a file with no `skin` gets the Tarot skin for `card_style: tarot` and Ledger for `card_style: ledger` (or any other value). With neither key, the skin is `tarot`. When both are present, `skin` wins.

The server checks only the shape of a skin id: a lower-case letter, then up to 31 lower-case letters, digits or hyphens. It keeps a well-formed id as given, and for one the dashboard does not know it draws the default skin, or the one matching `card_style` when that is set. An empty or malformed `skin` is treated as missing.

#### Defaults and existing installs

The default is the Tarot skin with the Arcanum theme. It applies only where nothing is stored:

- Arcanum writes its settings, defaults included, when it saves the file. Versions before skins saved `card_style: ledger` and `theme: tokyo-night`, so an install that ran one of them stays on Ledger and Tokyo Night until you change them in **Settings → Appearance**, even if you never chose them.
- Each browser also keeps its own theme and appearance, which win over the file. A stored theme or card style there counts as a choice and is kept.

Choosing a skin does not change the theme. The **Reset** button under **Fonts** resets the fonts and font sizes only.

The same **Appearance** section also exposes layout and repo-card controls:

- **Sidebar Icon Size** (`sidebar_icon_size`) — scales the icons in the header navigation (`small` keeps the original sizing).
- **Workspace Width** (`workspace_width`) — the cap of the centered, floating content panel. The panel stays a **centered float** rather than filling very wide/4K displays: each preset is a viewport-relative `clamp()` with a floor and a per-preset ceiling (`compact` ≈ 78vw → 1100px, `comfortable` ≈ 85vw → 1500px, `wide` ≈ 90vw → 1800px, `extra-wide` ≈ 94vw → 2200px). A `clamp()` ceiling only engages once the viewport reaches `ceiling ÷ vw-fraction`, so the presets settle at ~1410px, ~1765px, 2000px and ~2340px respectively. The default `comfortable` settles at a 1500px float, so 1440p/4K/ultrawide displays still get large balanced gutters that reveal the background animation while windowed laptops fill comfortably. Even the opt-in `extra-wide` stays a bounded float: a 2560px display caps at 2200px and keeps ~360px of total gutter.
- **Compact density** (`density`) — tightens spacing in lists & grids. `compact` sets a `data-density="compact"` attribute on the document root; cards, lists, and grids that opt in consume the `--arc-density-*` CSS custom properties (card padding, section gap, grid gap, row padding) so a single toggle restyles spacing app-wide without touching the active theme.
- **Show version** (`show_version`) — toggles the repo version pill on repo cards. The version is resolved per repo from `version.yaml` (falling back to `gol repo-version`) and is always shown on the repo Overview regardless of this toggle.
- **Card style** (set by `skin`) — chooses how repositories are drawn on the Repositories page. `ledger` is the wide card. `tarot` draws tall framed cards at least 14rem wide, as many to a row as fit, each with a sigil generated from the repo's name (the same name always gives the same sigil), a Roman numeral for its position, and an italic title that follows its state: The Still (clean), The Unwritten (uncommitted), The Herald (ahead), The Wanderer (behind), The Crossroads (diverged), The Tower (conflict), The Sleeper (frozen) and The Wheel (syncing). Sigil colour follows the same state. A star between the numerals marks a pinned card and a snowflake a frozen one. The actions (pull, amend, sync, terminal, docs, cantrips, freeze, pin) are a row of icons along the bottom. The live preview in Settings follows the chosen style.
- **Tarot card finish** — a Tarot card is drawn as printed paper: one paper image tinted by the theme, a dark ink frame with corner ornaments, and the sigil in an arch that keeps the theme's own dark colours, so the sigil shows its state colour and glow. Text, chips and icons on the paper use dark inks derived from the theme. The action icons along the bottom are always shown. A pinned card has a gilt rim in the theme's gold; a frozen card is iced over: cold paper, an ice rim, a sheet of ice with cracks, and short icicles under the top edge, and its sigil does not move on hover. A card whose repository has a high vulnerability runs a fever: amber paper, a hot rim, beads of sweat, an orange sigil and the title *The Ailing*. With a critical vulnerability it is sicker: red paper, scorched edges, a red rim whose glow pulses, and the title *The Afflicted*. A frozen card shows only the ice.
- **Tarot card hover** — pointing at a Tarot card moves only its sigil: the rays behind it turn slowly and its glow swells and fades. The card takes a purple edge and glow but does not move, so its action icons stay under the pointer. A syncing card keeps its spinning ring instead, and reduced-motion settings switch the motion off.
- **Card title font** (`card_font`, `card_font_size`) — the typeface and size of the name, label and numerals on Tarot cards, set under **Fonts** beside Interface, Code & Output and Terminal. The size is the repo name; the label and numerals scale with it. The default, `im-fell`, is IM Fell English, an old printing type with a true italic that ships with arcanum (SIL Open Font License 1.1), so it needs nothing installed and works offline. It has one weight, so names are not bold. `serif` is the machine's own serif, `interface` follows the Interface font, and the rest are fonts already on the machine.
- **Card labels** (`label_custom`, `label_ai`, `label_state`) — the italic line under the name on a Tarot card comes from a fixed chain, and the first source that is switched on and has a text is shown: a label you typed, then the AI suggestion, then the state title. Switch all three off for no label. Labels are set per repository in its detail pane (**Overview → Card label**): type your own and save, or press **Suggest** to have the AI CLI chosen in General settings write one, **Suggest again** to replace it, **Clear** to drop it. **Suggest missing labels** in Settings asks for every repository without a suggestion, one at a time. A suggestion is only ever requested when you press a button, and is saved in `repo_labels` so it is asked for once. For a suggestion the CLI is run with no tools, from an empty directory, and is given the repo's name, its top-level file names and the start of its README; the reply is kept only if it is one to five plain words.
- **Background glyph set** (`background_glyphs`) — under **Background Animation**. `classic` draws plain outlines and round orbs. `arcane` draws ringed sigils (stars and polygons inside a circle) and small travelling symbols (star, diamond, cross, triangle) in their place, at the same size, glow and theme colours. Plugin glyphs change too: a rune becomes a double ring holding a hexagram, an aspect a ring holding a diamond and a four-point star. `auto` uses `arcane` with Tarot cards and `classic` with Ledger cards. Unknown values fall back to `auto`.

The Appearance settings are grouped into collapsible sections (Theme, Fonts, Layout, Style, Background Animation) that default to collapsed; each section remembers its open/closed state across sessions. **Style** picks the skin from one sample card each. The Card title font and Card labels settings are shown only while the skin draws Tarot cards.

Font values are catalog identifiers (e.g. `inter`, `fira-code`, `cascadia-code`) that resolve to a CSS font-family stack on the client; unavailable families fall back gracefully. Apart from IM Fell English for Tarot cards, no fonts are bundled — the curated lists name common/system families. Changes apply live and persist to both the browser and the server config.

```yaml
appearance:
  ui_font: inter
  ui_font_size: 15
  code_font: fira-code
  code_font_size: 14
  terminal_font: cascadia-code
  terminal_font_size: 14
```

### `agent_cli`

| Field | Type | Default | Range |
|-------|------|---------|-------|
| `agent_cli` | `string` | `"claude"` | `claude`, `copilot` |

The AI coding CLI arcanum runs whenever it drives an agent on your behalf — the **Security → Fix CVEs** workflow and Tarot card label suggestions. Managed from **Settings → General → AI CLI**. The selected CLI must be installed and signed in for the user the daemon runs as; an unsupported value falls back to `claude`.

| `agent_cli` | Command arcanum runs for Fix CVEs, in the fix worktree |
|-------------|------------------------------------------|
| `claude` | `claude -p "<prompt>" [--model <claude.model>] --dangerously-skip-permissions` |
| `copilot` | `copilot -p "<prompt>" --model <copilot.model> --allow-all` |

Both run unattended with every tool pre-approved, inside a dedicated git worktree created for the fix. The worktree is `<repo>-security-fix`, next to the repository. If something is already at that path and it is not Arcanum's own fix worktree, Fix CVEs stops with an error and leaves it alone. Resuming a failed fix applies the same test: the saved worktree is reused only if it is still Arcanum's worktree of the repository with a fix branch checked out, and otherwise the fix starts fresh. The CLI that ran the fix is credited in the commit's `Co-authored-by` trailer and in the PR body.

### `claude`

| Field | Type | Default | Range |
|-------|------|---------|-------|
| `claude.model` | `string` | `"default"` | `default`, `opus`, `sonnet`, `haiku`, or a full model id |

The model passed to `claude --model` when `agent_cli` is `claude`. `default` passes no `--model` flag, so the Claude CLI uses whatever model it is configured for. Managed from **Settings → General → Claude Model**. Model ids are validated against `^[A-Za-z0-9][A-Za-z0-9._-]*$` before they reach the shell; anything else falls back to `default`.

### `copilot`

Used only when `agent_cli` is `copilot`.

| Field | Type | Default | Range |
|-------|------|---------|-------|
| `copilot.model` | `string` | `"claude-opus-5"` | any model id available to your Copilot account |

The AI model arcanum passes to `copilot --model` whenever it drives the Copilot CLI on your behalf. Managed from **Settings → General → Copilot Model**, which appears once **AI CLI** is set to GitHub Copilot.

The picker is populated at runtime by asking the installed CLI over the [Agent Client Protocol](https://agentclientprotocol.com) (`copilot --acp`) which models it can use, so it lists only models your account actually has access to — the same set the CLI's own `/model` picker offers. The result is cached for an hour.

If the CLI cannot be reached, the API still returns a small built-in list, so the setting stays a dropdown and simply gains a notice that a built-in list is being shown; those entries are best-effort and are not guaranteed to be accepted by your account. When a list had been discovered earlier but the refresh fails, that expired list is shown instead of the built-in one. The field degrades to a free-text input only when the model endpoint itself fails or reports no models at all, so a model id can still be entered by hand.

The default is `claude-opus-5`: CVE remediation benefits from a high-capability model. If the catalogue offers an `auto` entry, selecting it lets the Copilot CLI pick the model itself.

**Stale model auto-fix.** Model identifiers are retired as GitHub ships new ones. When the configured model is no longer offered *by a live catalogue read from the CLI*, arcanum upgrades it to the newest surviving model in the same family — preferring an identical variant suffix — and writes the correction back to `config.yaml`:

- `claude-opus-4.6` → `claude-opus-5`
- `claude-opus-4.5-fast` → `claude-opus-4.8-fast`
- unrecognised family → `claude-opus-5` (the default)

The safety net is catalogue-aware: `claude-opus-5` is only written back when your catalogue actually offers it. An account whose catalogue has no Opus 5 falls back to `auto` if that is offered, and otherwise to the first model the catalogue does list, so the auto-fix never persists a model discovery has already proved unavailable.

The correction is logged and surfaced in Settings, so a fix run never fails because of a model id that quietly disappeared. It is deliberately conservative: it runs **only** when the catalogue is authoritative, meaning it was read live from the CLI. Neither the built-in fallback list nor an expired cache served after a failed refresh can rewrite your configuration — a failed discovery leaves the configured value untouched and simply uses it as-is. The correction is also skipped if you saved a different model while discovery was in flight, so an explicit choice always wins.

Model ids are validated against `^[A-Za-z0-9][A-Za-z0-9._-]*$` before they reach the shell, both on save and at invocation time; anything else falls back to the default, `claude-opus-5`, or to the closest available model when the catalogue does not offer it. The leading character must be alphanumeric so that a model id can never be read by `copilot` as a command-line option.

```yaml
copilot:
  model: claude-opus-5
```

### `notification_preferences`

| Field | Type | Default |
|-------|------|---------|
| `notification_preferences` | `object` | *(see below)* |

Controls which notifications are delivered, how loudly, and whether bursts are rolled up into per-category summaries. Managed from **Settings → Notifications**. The architecture is described in [Notification System](/docs/architecture/notification-system/); this section documents the on-disk YAML shape.

> **YAML keys differ from the JSON/API names.** The config file uses `snake_case` keys derived from the Go struct's `yaml:` tags. The REST API (`/api/notifications/preferences`) uses `camelCase`. For example the config's `min_severity`, `include_success`, `break_out_errors`, `muted_types`, and `schema_version` are `minSeverity`, `includeSuccess`, `breakOutErrors`, `mutedTypes`, and `schemaVersion` over the wire.

#### Top-level fields

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | `bool` | `true` | Master switch. When `false`, nothing is delivered, regardless of any other setting. |
| `categories` | `map` | all categories on | Per-category delivery contract, keyed by category name — see below. |
| `muted_types` | `string[]` | `[]` | Fully-qualified event types to suppress regardless of category (e.g. `security.scan.failed`). Never bare category names. |
| `digest` | `object` | enabled, 2m | Global roll-up controls — see below. |
| `desktop_when_hidden` | `bool` | `true` | Only raise desktop notifications while the browser tab is hidden. |
| `collapse_repeats` | `bool` | `true` | Fold adjacent repeats of the same event on the same repo. Applies **only when digest mode is off**; digest subsumes it. `session_waiting` is never folded. |

#### `categories.<name>`

Each of the four categories (`refresh`, `security`, `command`, `system`) has a contract:

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | `bool` | `true` | Whether the category is live at all. |
| `min_severity` | `string` | `info` | Severity floor: `info` \| `warning` \| `error`. Order is `info < warning < error`. Does **not** govern `success` — see `include_success`. |
| `include_success` | `bool` | `true` | Whether success notifications are delivered. Success sits on its own axis because it is a kind of outcome, not a level of severity, so it is independent of `min_severity`. |
| `desktop` | `bool` | `false` | Whether this category may raise desktop notifications. |

Because the two are independent, all of these are expressible:

| Want | `min_severity` | `include_success` |
|------|----------------|-------------------|
| Everything | `info` | `true` |
| Chatter and problems, but no success confirmations | `info` | `false` |
| Outcomes and problems, no routine chatter | `warning` | `true` |
| Problems only | `warning` | `false` |
| Errors only | `error` | `false` |

> **Upgrading from a `success` floor.** Earlier releases put `success` on the
> severity ladder, so `min_severity: success` was a valid setting. On first load
> it is rewritten to `min_severity: warning` + `include_success: true`, which
> delivers exactly the same set of notifications. A `schema_version` key records
> that the conversion has run so it is never reapplied — without it, anyone who
> later set `include_success: false` on an `info` floor would have it forced
> back on at the next save.

#### `digest`

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | `bool` | `true` | Roll a window's notifications into one summary per category. Makes an `info` floor survivable. |
| `window` | `string` | `2m` | Collection window: `30s` \| `2m` \| `5m` \| `15m`. An unrecognised value is corrected to `2m`. |
| `break_out_errors` | `bool` | `true` | Deliver `error`-severity events immediately instead of holding them behind the window. |
| `include_desktop` | `bool` | `true` | Also roll up desktop notifications. When `false`, toasts and the panel are digested but desktop popups stay per-event. |

The window is a closed set rather than a free-form duration, so a typo in `config.yaml` cannot produce a 40-hour buffer.

#### Worked example

A user who wants outcomes without chatter: security errors popped on the desktop immediately and refresh activity rolled into the digest rather than interrupting. Every category states both axes explicitly — `min_severity` only ever takes `info`, `warning` or `error`, and success is carried by `include_success`.

```yaml
notification_preferences:
  enabled: true
  categories:
    # "Outcomes and problems, no routine chatter" is warning + include_success,
    # not a success floor: success is a separate axis, not a rung on the ladder.
    refresh:   { enabled: true,  min_severity: info,    include_success: false, desktop: false }
    security:  { enabled: true,  min_severity: warning, include_success: true,  desktop: true }
    command:   { enabled: true,  min_severity: warning, include_success: true,  desktop: false }
    system:    { enabled: true,  min_severity: info,    include_success: false, desktop: false }
  muted_types:
    - command.complete          # never notify on plain command completion
  digest:
    enabled: true
    window: 5m
    break_out_errors: true      # a failed scan never waits behind 38 refreshes
    include_desktop: false      # digest toasts, keep desktop popups per-event
  desktop_when_hidden: true
  collapse_repeats: true
```

Security errors still break out of the digest and hit the desktop because `break_out_errors` is on and `security.desktop` is `true`; everything else in a 5-minute window interrupts once, as a single "Security · N notifications" / "Git · N notifications" summary, instead of once per event.

The summary replaces interrupting surfaces only — toasts here, and desktop popups too when `include_desktop` is on. It is transient and is never archived, so the panel still lists each individual notification the summary counted; the roll-up quietens the interruptions without thinning the history.

#### Upgrading from a pre-redesign config

Older releases stored a single global severity floor and a single global desktop switch:

```yaml
notification_preferences:
  enabled: true
  browser_notify: false
  min_severity: warning
  muted_types:
    - security          # a bare category name
    - refresh.error     # a real event type
```

You do not need to edit this by hand. On first read after upgrading, `Normalize()` migrates it automatically:

- **`min_severity`** and **`browser_notify`** are copied onto **every** category's `min_severity` / `desktop`, then the old global keys are cleared.
- **Bare category names in `muted_types`** (like `security`) are converted into a **disabled category** (`security.enabled: false`) — reading them as what they plainly meant. In older releases these entries never actually suppressed anything, because every filter compared them against fully-qualified event types; migration fixes that silently-broken muting. Genuine event-type entries (like `refresh.error`) are kept in `muted_types`.
- Any category that no longer exists is dropped.

The migrated config is written back on the next save, so the legacy keys disappear once the preferences are next updated from the UI.

## Logging


When the dashboard server runs (either manually or as a daemon), logs are written to:

```
~/.local/state/arcanum/logs/arcanum.log
```

In foreground mode (manual `arc daemon foreground`), logs are written to **both** stdout and the log file.

The log directory is created automatically by `arc daemon install`. It lives under your XDG state directory, so no elevated privileges are needed; `arc daemon foreground` creates it on demand and falls back to stdout-only logging if it cannot.

### Rotation

The daemon rotates its own log file in-process. `logrotate` is not used, because its system configs live in root-owned `/etc/logrotate.d` and it does not traverse home directories. The policy is:

- **Rotation trigger:** File exceeds 10 MB (size-based only, no time trigger)
- **Retention:** 4 rotated copies
- **Compression:** Enabled (gzip)
- **Archives:** `arcanum.log.1.gz` … `arcanum.log.4.gz`, shifted down on each rotation

Rotation is all-or-nothing. The new archive is compressed to a scratch file and only promoted once it is complete, and the retention shift that frees the `.1.gz` slot is rolled back if that promotion fails — including the archive that aged out, which is moved aside rather than deleted until the rotation has committed. The shift itself aborts and rolls back on any rename failure other than a missing slot, so a partially shifted retention set is never promoted over. A rotation that cannot complete therefore leaves both the live log and every existing archive exactly as they were.

## Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `XDG_CONFIG_HOME` | Base directory for config files and the systemd user unit | `~/.config` |
| `XDG_STATE_HOME` | Base directory for the daemon log directory | `~/.local/state` |
| `ARCANUM_DEV_ORIGIN` | One extra browser origin trusted by the daemon, for frontend development (see [`allowed_origins`](#listen_address-and-allowed_origins)) | *(unset)* |
| `INVOCATION_ID` | Set automatically by systemd — tells `arc daemon foreground` it is running as a service (do not set manually) | *(unset)* |

When `XDG_CONFIG_HOME` is set, the config file moves to `$XDG_CONFIG_HOME/arcanum/config.yaml`.

## Bash Completion

The `task dev` workflow automatically generates bash completion:

```
~/.config/arcanum/arc.completion
```

This file is sourced from `~/.bashrc`. If you need to regenerate it manually:

```bash
arc completion bash > ~/.config/arcanum/arc.completion
```

Arcanum also supports `zsh`, `fish`, and `powershell` completions:

```bash
arc completion zsh    # Zsh
arc completion fish   # Fish
arc completion powershell  # PowerShell
```
