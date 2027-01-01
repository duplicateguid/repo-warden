+++
title = "Settings"
description = "Set up repositories, appearance, pull requests, updates and notifications."
icon = "settings"
draft = false
toc = true
weight = 160
tags = ["dashboard", "settings", "appearance", "notifications"]
+++

Settings changes how Arcanum behaves and looks. Open it with its icon. A rail lists the sections, and changes are saved as you make them. Most settings are written to the [configuration file](../../configuration/).

The **Search settings** box in the top bar lists matches from every section together and opens the groups that hold them. The version number at the bottom opens the release notes.

## General

| Setting | What it does | Key |
|---------|--------------|-----|
| Terminal Emulator | The program **Open in terminal** starts, such as `ghostty`, `kitty` or `alacritty` | `terminal_emulator` |
| Editor | The command **Open in editor** starts, such as `code`, `zed` or `nvim`. Empty uses `$VISUAL`, then `$EDITOR`; under the background service these are the values saved by [`arc daemon install`](../../getting-started/service/#environment-variables) | [`editor`](../../configuration/repositories-and-sync/#editor) |
| AI CLI | Claude (default) or GitHub Copilot, used to fix CVEs, suggest labels and start agent sessions on instruction files | `agent_cli` |
| Claude Model / Copilot Model | The model that CLI uses | `claude.model`, `copilot.model` |
| Auto-Refresh Interval | How often the daemon [syncs](../repositories/#syncing) every repository that is not frozen, 0 (off) to 120 minutes. Default 30. A change applies without a restart | `refresh_interval` |
| Remove stale worktrees automatically | The scheduled sync removes landed and orphaned worktrees, including ignored files. Off by default | `worktree_auto_prune` |
| Daily security scan | [Scans](../repository-detail/#daily-scan) in the background each repository that has no scan from the last 24 hours. On by default | `daily_scan` |
| Assisted rebase | An agent resolves the [rebase conflicts](../../cli-reference/sync/#assisted-rebase) of a sync in your working tree, and Arcanum pushes a result that passes its checks. Off by default | `assisted_rebase` |
| Background jobs | Runs work in [jobs](../jobs/) that go on when the page is closed or the daemon restarts, where pueue is installed. On by default | [`jobs.enabled`](../../configuration/repositories-and-sync/#jobsenabled) |
| Cluster Poll Interval | How often cluster data is read. Shown with the `clusters` aspect | `cluster_poll_interval` |
| Session History Size | How much command output is kept for each repository, up to 10 MB. 0 turns it off. Default 2 MB | `max_session_size_mb` |
| Instruction weight budget | About how many tokens of your own instructions a session may start with before the Instructions tab reports [Weight](../instructions/#weight-budget). Default 8,000, at least 1,000 | `instructions.weight_budget_tokens` |
| Server Port | The daemon's port, 8420 by default. Restart the daemon after changing it | `server_port` |

## Repositories

- **Scan Roots**: folders that are searched for repositories. Type a path and select **Add** to scan it at once.
- **Tracked Repositories**: the list of repositories. Removing one stops tracking it and leaves the files alone.

## Appearance

![Settings, Appearance: the live preview above the theme, font, layout and style sections](../../../screenshots/settings-appearance.jpg)

A **Live Preview** at the top shows a sample card, buttons and code and terminal text as you change them. The sections below can be collapsed.

| Section | What you can change |
|---------|---------------------|
| Theme | The colours: Tokyo Night, Neon Arcana, Ember & Obsidian, Synthwave, Rosé Pine, Arcanum (default) and Obligatory Light Theme |
| Fonts | Family and size for the interface, code and output, terminal and Tarot card names, with **Reset** |
| Layout | Sidebar icon size, workspace width (Compact, Comfortable, Wide or Extra Wide) and **Compact density** |
| Style | The card style, card labels and **Show version** |
| Background Animation | A master switch, the glyph set, the layers and the arrival effects |

Turn the background animation off if it uses too much CPU on your machine. It pauses while the tab is hidden, and does not run when your system asks for reduced motion.

The card style is **Tarot** (tall framed cards with a sigil, the default) or **Ledger** (wide cards on flat panels). It works with any theme. See [Card styles and labels](../repositories/#card-styles-and-labels).

Inter and IM Fell English come with the dashboard. Other fonts must be installed on your computer.

Theme and appearance choices are kept by the browser and also saved to the configuration (`theme` and `appearance`), which a browser with no choice of its own starts from. Background animation choices stay in the browser.

## Pull Requests

| Setting | What it does |
|---------|--------------|
| List Layout | Ledger style only: the layout of the [list](../pull-requests/) |
| Display Fields | Which details show: review decision, CI status, diff size, age, target branch and draft status |
| Auto-refresh interval | How long the list and the pull requests on repository cards are cached, 120 minutes by default (`pr_cache_ttl_minutes`) |
| Expanded view | Ledger style only |

## Updates

**Auto-update** (`auto_update`, on by default) checks every 24 hours. You can also choose whether the page reloads after an update, and use **Check for Updates** to check now. On macOS, **Auto-update** and **Check for Updates** are disabled: run [`arc update`](../../cli-reference/update/), then restart `arc daemon foreground`.

## Notifications

![Settings, Notifications: the delivery matrix for each category, digest and delivery options](../../../screenshots/settings-notifications.jpg)

**Enable notifications** is the master switch. When it is off there are no pop-up messages, desktop notifications or bell badge.

Choose delivery for each category: **Git** (fetch and pull sweeps and divergence), **Security** (scans and automated fix pull requests), **Commands** (long-running commands), **Jobs** ([background jobs](../jobs/) other than commands that have ended) and **System** (the daemon, updates and agent sessions waiting for you).

| Column | What it does |
|--------|--------------|
| Min severity | Hides anything quieter than info, warning or error |
| Success | Whether to report successes |
| Desktop | Raise a desktop notification. Your browser asks for permission the first time |
| On | Turns the category off altogether |

Other options:

- **Digest mode** (on by default) rolls notifications up into one for each category over 30 seconds, 2 minutes (default), 5 minutes or 15 minutes. It can still deliver errors at once, and can roll up desktop notifications too. A waiting agent session is always delivered on its own.
- **Desktop only when tab is hidden** (on by default) holds back desktop notifications while you are looking at the dashboard.
- **Collapse repeats** (on by default) folds bursts of the same event on one repository into one, when digest mode is off.
- **Test delivery** sends a notification for a category and says whether it was delivered, held for a digest or suppressed.

See [Notifications configuration](../../configuration/) for the keys.

### The notification bell

The bell in the top bar counts unread notifications. It rings, and the count turns red, only while one of them is an error or a warning.

Selecting the bell opens one list of every category, newest first, with each notification's severity. Back-to-back repeats of the same event on one repository are shown once. Select a row that leads somewhere to open it. **Clear all** deletes them. Arcanum keeps the newest 500 for up to 30 days, in `~/.config/arcanum/notifications.json`. If that file cannot be parsed, Arcanum renames it to `notifications.json.corrupt-<time>`, starts an empty list and names the new file in the [daemon log](../../configuration/server-and-tls/#logs). After a lost connection to the daemon, the list is fetched again once it is back.

A pop-up message with a destination has an **Open** button, and clicking a desktop notification brings the dashboard to the front and opens the same place. No pop-up messages appear while the list is open.
