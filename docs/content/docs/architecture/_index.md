+++
title = "Architecture"
description = "System design, packages, and data flow."
icon = "architecture"
draft = false
toc = true
weight = 450
+++

Arcanum is designed as a single Go binary that bundles a CLI, REST API, and React web dashboard. This page explains the key design decisions and how the pieces fit together.

## Design Principles

1. **Single binary** — One `arc` binary provides the CLI, server, and daemon management. No external databases.
2. **Shell out to git** — Rather than using a Go git library (like go-git), Arcanum calls the user's installed `git` binary. This ensures behavior matches what the user sees in their terminal and avoids edge cases with library implementations.
3. **Embedded frontend** — The React dashboard is compiled to static assets and embedded into the Go binary via `//go:embed`. No separate web server or CDN needed.
4. **Local only** — Arcanum is a developer workstation tool. The server binds to localhost by default, serves HTTPS (HTTP under WSL) and requires a per-start token on API and WebSocket calls.
5. **Optional daemon** — The dashboard can run as a systemd service for always-on access, but works equally well as a one-off foreground process.

## Package Overview

```
projects/arcanum/
├── main.go                        # Entry point → cmd.Execute()
├── cmd/                           # CLI layer (cobra commands)
│   ├── root.go                    # Root command + version vars
│   ├── scan.go, status.go         # arc scan / status
│   ├── pull.go, refresh.go, sync.go, amend.go, pr.go, ssh.go
│   ├── cantrip.go, codex.go, rune.go, aspect.go
│   ├── tls.go, update.go          # arc tls / update
│   ├── daemon_foreground.go       # arc daemon foreground (logging + service-aware)
│   └── daemon.go                  # arc daemon {install,remove,start,stop,restart,logs}
├── internal/
│   ├── agentcli/                  # Command lines for the AI CLIs (Claude, Copilot)
│   ├── auth/                      # API token authentication
│   ├── cantrip/                   # Cantrip execution
│   ├── cluster/                   # Helm chart scanning for the Clusters aspect
│   ├── codex/                     # Plugin registry and built-in runes/aspects
│   ├── config/config.go           # YAML config load/save/mutate
│   ├── copilotmodels/             # Copilot CLI model discovery
│   ├── daemon/                    # Systemd user service management
│   │   ├── daemon.go              # Install/Remove/Start/Stop/Restart/IsActive
│   │   └── templates.go           # Systemd user unit template
│   ├── docserver/                 # Runs `hugo serve` for a repo's docs
│   ├── familiar/                  # Agent session registry, worktree states and prune planning
│   ├── git/                       # Git operations, sync, amend, worktrees, PathToID
│   ├── github/                    # GitHub (gh CLI) integration
│   ├── golemstats/                # Summarises golem's saved run history
│   ├── health/                    # Probes a running daemon's health endpoint
│   ├── hostsetup/hostsetup.go     # Read-only check of hostname + port readiness
│   ├── notification/              # Real-time notification system
│   │   ├── types.go               # Data model, severity, categories, event types
│   │   ├── bus.go                 # In-process pub/sub event bus
│   │   ├── store.go               # File-backed persistent storage
│   │   ├── hub.go                 # WebSocket push channel
│   │   ├── digest.go              # Per-category roll-ups
│   │   ├── helpers.go             # Nil-safe publish helper
│   │   └── preferences.go         # Delivery filtering preferences
│   ├── parallel/                  # Bounded-concurrency helpers
│   ├── plugin/                    # Plugin discovery, manifests, lifecycle
│   ├── refresh/refresh.go         # Fetch remotes + fast-forward branches
│   ├── repolabel/                 # Tarot card labels (typed or AI-suggested)
│   ├── scanner/scanner.go         # Recursive .git discovery
│   ├── scheduler/scheduler.go     # Periodic auto-refresh timer
│   ├── security/                  # CVE scanning, SARIF parsing and fixes
│   ├── server/
│   │   ├── server.go              # Chi router + REST handlers + SPA serving
│   │   ├── security.go            # CSP and security headers
│   │   ├── zellij_reaper.go       # Background reaper for orphaned/dead Zellij sessions
│   │   ├── notification_handlers.go # Notification REST endpoints
│   │   └── embed.go               # //go:embed all:dist
│   ├── session/                   # Command session persistence
│   ├── shellenv/                  # Resolves the shell used to run commands
│   ├── terminal/                  # PTY sessions for the in-browser terminal
│   ├── tls/                       # TLS certificate management
│   ├── ui/theme.go                # CLI lipgloss palette
│   ├── updater/                   # Self-update from GitHub releases
│   └── usage/                     # Local feature-usage and error records
├── packages/                      # Shared workspace packages
│   ├── ui/                        # @loom/ui — shadcn/ui components
│   └── utils/                     # @loom/utils — cn() utility
└── src/                           # React frontend
    ├── app/App.tsx                # Router + app shell host
    ├── app/shell/                 # Header navigation + panel shell (destinations registry, AppShell, Dock, SecondaryRail, PanelHeader, ShellContext)
    ├── app/views/                 # Routed destination views (Repositories, RepoDetail, PullRequests, Clusters, Codex, Stats, Settings)
    ├── app/api/                   # Typed API clients
    ├── app/skins/                 # Skin registry, slots, primitives and per-skin presenters
    ├── app/context/, app/hooks/, app/lib/
    └── app/components/            # RepoCard, RepoCardTarot, SettingsContent, BackgroundAnimation, …
```

## Data Flow

### CLI Commands

```
User runs `arc status`
  → cmd/status.go loads config (internal/config)
  → For each repo path, calls git.GetRepoInfo (internal/git)
    → Shells out to `git rev-parse`, `git status`, `git rev-list`, `git log`
  → Formats results with lipgloss table (internal/ui)
  → Prints to stdout
```

### Web Dashboard

```
User runs `arc daemon foreground`
  → cmd/daemon_foreground.go opens ~/.local/state/arcanum/logs/arcanum.log (MultiWriter to stdout + rotating file)
  → If daemon service is active, stops it (sets wasRunning flag)
  → Starts HTTP server (internal/server) with log writer
  → Starts the Zellij session reaper (sweeps orphaned + dead sessions on startup, every 5m, and on shutdown)
  → Chi router serves:
      /api/*     → REST handlers (JSON)
      /*         → Embedded React SPA (static files)
  → On Ctrl+C: graceful shutdown, restores daemon if wasRunning
  → Browser loads index.html → React app boots
  → The Repositories view calls GET /api/repos on mount
  → RepoCard components render with status, branch, actions
  → Pull button → POST /api/repos/:id/pull → re-fetch status
  → Scan dialog → POST /api/scan → re-fetch repos
```

## Key Subsystems

### Config (`internal/config`)

- Loads from `~/.config/arcanum/config.yaml` (XDG-compliant)
- Creates config directory and file on first save
- Provides `AddRepo()` and `AddScanRoot()` with deduplication
- `FindRepo()` supports matching by basename or full path

### Git Operations (`internal/git`)

- All operations use `git -C <path> <command>` to run in the correct directory
- `GetRepoInfo()` collects: branch, porcelain status, ahead/behind counts, last commit time, last pull time
- Status priority: Conflict > Uncommitted > Diverged > Ahead > Behind > Clean
- `PathToID()` converts absolute paths to deterministic IDs: `/` and `.` become `-`, and every other byte that is not URL-safe is hex-escaped as `~XX` — including the Windows separator `\` (`~5C`) and drive colon `:` (`~3A`), so `C:\src\repo` becomes `C~3A~5Csrc~5Crepo`. `~` itself escapes to `~7E`. IDs longer than 64 characters keep their tail and gain a 128-bit truncation digest, so two long paths sharing a tail stay distinct. `LegacyPathToID()` reproduces the earlier scheme — `/` and `.` replaced, everything else left as-is, bare truncation to 64 characters, no digest — and exists only so startup can migrate state stored under the old IDs
- Last pull time is derived from the `FETCH_HEAD` file's modification timestamp
- `ListWorktrees()` parses `git worktree list --porcelain` and enriches each entry with per-worktree status and whether its branch has been merged into the default branch (`git merge-base --is-ancestor`). `RemoveWorktree()` wraps `git worktree remove`, which without `--force` refuses a dirty or locked worktree. Both the status read and the removal set `status.showUntrackedFiles=normal`, so a user setting of `no` cannot hide untracked files from either. A prune is planned by `familiar.PlanPrune()`, which picks the landed and orphaned worktrees and keeps any with a live session, a lock, uncommitted changes, or another worktree or tracked repository inside it, and any Claude subagent worktree while a session is live in the repository; the server then reads the sessions again before each removal and removes each one without `--force`. The security fix job locks its worktree while its agent works there, because that agent is in no session registry. `GetRepoInfo()` attaches the worktree list only when a repo has more than one worktree, keeping the common single-worktree case cheap

### Scanner (`internal/scanner`)

- Walks the filesystem with `filepath.Walk`
- Identifies repos by the presence of a `.git/` directory
- Skips hidden directories (prefixed with `.`) other than `.git`
- Skips linked worktrees (a `.git` *file* containing a `gitdir:` gitlink) so they are surfaced under their parent repo rather than as standalone repos
- Returns sorted list of absolute paths

### Daemon (`internal/daemon`)

- Manages a systemd **user** unit at `~/.config/systemd/user/arcanum.service`, so no lifecycle command needs sudo
- Rotates logs in-process (10 MB size limit, 4 gzipped rotations); logrotate cannot reach home directories
- Creates and manages the log directory at `~/.local/state/arcanum/logs/`
- Install, remove, start, stop and restart all shell out to `systemctl --user`; only migration away from the legacy system-scope unit uses non-interactive `sudo -n`, on a best-effort basis
- Migration is staged so the host is never left without a daemon: the user unit is written, reloaded and enabled *before* the legacy system service is touched; the legacy service is disabled and only then stopped immediately before the new one starts, so a failed stop can be undone by simply re-enabling it; and the legacy unit files are deleted only once the user service has been confirmed to be *serving* — `systemctl start` returns as soon as a `Type=simple` process is forked, so being active proves nothing, and the install instead polls the daemon's own `/api/health` endpoint (`internal/health`) on the configured address. Verifying the response body also proves it is arcanum answering rather than whatever else held the port. Any install that cannot finish disables the staged user unit again, so a failed attempt never leaves something `default.target` could start at the next login. If the start fails, or the service never answers its health endpoint, the legacy service is re-enabled and restarted (or the exact commands are reported when `sudo -n` has expired)
- `IsActive()` checks service status via `systemctl --user is-active --quiet`

### Server (`internal/server`)

- **Router:** Chi v5 with custom request logger and Recoverer middleware
- **Logging:** Accepts an `io.Writer` for request logging — foreground mode uses `io.MultiWriter(stdout, logFile)`, tests use `os.Stderr`
- **API:** REST endpoints under `/api` including session persistence endpoints
- **Frontend:** Embedded via `//go:embed all:dist` — the Vite build output in `internal/server/dist/`
- **SPA fallback:** Unmatched routes serve `index.html` for client-side routing
- **Host check:** every request's `Host` must name this daemon (`localhost`, a loopback IP, `arcanum`, the listen address, or the host of an `allowed_origins` entry); otherwise `421`. Over plain HTTP, `arcanum` is accepted only when `/etc/hosts` maps it to `127.0.0.1` (read at startup) and the daemon is not under WSL, or when its origin is listed in `allowed_origins`
- **CORS and WebSocket Origin:** cross-origin access is limited to `allowed_origins`, plus the origin in `ARCANUM_DEV_ORIGIN` when that is set. A same-origin WebSocket must match the scheme too, so a TLS-terminating proxy in front of a plain-HTTP daemon must be listed. See [Configuration](../configuration/#listen_address-and-allowed_origins)
- **Auth:** `/api` (except `/api/health` and `/api/version`) and the `/ws/*` endpoints require the per-start token
- **Terminal:** `handleRepoTerminal` and `handleResumeFamiliar` open a window of the configured terminal emulator (`terminal_window.go`)
- **Zellij reaper (`zellij_reaper.go`):** Long-lived agent backends (e.g. `copilot --server --stdio`) spawn `zellij --server` sessions that are abandoned without being torn down. They do **not** transition to `(EXITED)` — the server keeps running forever waiting for a re-attach that never comes — so they pile up as live-looking sessions plus serialized folders under `~/.cache/zellij`. `StartZellijReaper` runs a background loop that detects these orphans by scanning `/proc`: a `zellij --server <socket>` process is reaped only when **all** of the following hold — (1) its session socket has **no established (connected) client** in `/proc/net/unix` (the hard safety gate, so a terminal the user actually has open is never touched), (2) its parent is PID 1 (re-parented to init after its launcher exited), and (3) its server process is at least `DefaultZellijMinAge` (2 minutes) old (to avoid racing a still-launching session). It also still sweeps any genuinely `(EXITED)` sessions reported by `zellij list-sessions`. Targets are removed with `zellij delete-session --force`, which terminates the running server, deletes the `/run` socket, and clears the `~/.cache/zellij` folder. The reaper runs on daemon startup (clearing the backlog), every `DefaultZellijReapInterval` (5 minutes), and once more on shutdown; it is a no-op when `zellij` is not installed. The interval and minimum age are configurable without a rebuild via `zellij_reap_interval_minutes` (default 5; set to 0 or a negative value to disable) and `zellij_reap_min_age_minutes` (default 2) in the config file. Every sweep logs a concise line — `zellij-reaper: sweep: scanned=N protected=N targeted=N reaped=N` — so the behavior is observable in the daemon logs.
- **Command Runner:** Streams command execution over SSE; buffers output and persists each completed command as a session entry via `session.Store.Append()`

### Session (`internal/session`)

- Persists the output of commands run from the dashboard (not the interactive Terminal tab), per repository, to `~/.config/arcanum/sessions/<repo-id>.json`
- Atomic writes via temp file + rename to prevent corruption
- Two-phase size trimming: (1) compact old entries (strip output, keep metadata), (2) drop oldest compacted entries FIFO — last 5 entries always protected
- Size estimation uses fast approximation (no full JSON marshal) to avoid overhead on every append
- Thread-safe via `sync.Mutex` (single writer, concurrent readers via locking)

### Refresh (`internal/refresh`)

- Performs per-repo refresh: `git fetch --all --prune` followed by branch fast-forward
- Iterates all local branches with upstream tracking info
- Fast-forwards branches that are behind upstream and not diverged
- Current branch uses `git pull --ff-only`; other branches use `git branch -f`
- Returns detailed per-branch results with status (updated, up-to-date, skipped, no-upstream, error)

### Scheduler (`internal/scheduler`)

- Runs a smart sync of every tracked repo (`git.SyncRepo`, the logic behind [`arc sync`](../cli-reference/sync/)) on a configurable timer (default: 30 minutes), skipping excluded repos
- Tracks `lastRefreshed` timestamp and `lastResult` summary
- `POST /api/refresh` runs the same per-repo sync in the server and records the result here
- Can be started/stopped at runtime; interval is set from `config.RefreshInterval`

### Notification System (`internal/notification`)

- **Event bus** — In-process pub/sub with bounded channels (256 buffer), fan-out to multiple subscribers, drop-oldest overflow
- **Store** — File-backed JSON persistence at `~/.config/arcanum/notifications.json` with auto-prune (500 items, 30 days), atomic writes
- **WebSocket hub** — Real-time push to browser clients with ping/pong keep-alive and slow client eviction
- **Preferences** — Per-category delivery filtering, success toggles, desktop delivery, and digesting stored in `config.yaml`
- Event sources (scheduler, server sync, security scan and fix pipelines, command runner, updater) emit events via nil-safe `PublishIfBus()` helper
- REST API under `/api/notifications` for list, mark-read, delete, unread count, preferences, metadata and test delivery
- See [Notification System](/docs/architecture/notification-system/) for full architecture details

### Security Scan Pipeline

The security scan follows the repo type and sync state rather than a single hard-coded path.

1. For Golem-ecosystem repos, the pipeline runs `gol build --skip-validation --generate-sbom` before `gol validate security` whenever a fresh SBOM is needed. The build is skipped only when the repo had no sync updates and `artifacts/sboms/` is already populated; a repo that has never been built still gets SBOMs on its first scan.
2. For non-Golem repos, the pipeline runs only `gol validate security` — there is no pre-scan build step.
3. `artifacts/sarif/security/` is cleared immediately before every validation, so stale SARIF output cannot be re-parsed.
4. The scan discovers all `.sarif` reports newest-first and merges them after deduplicating on `(CVE, Package, Installed, Type)`.
5. `POST /repos/{id}/security/scan` accepts `{"rebuild": boolean}` with default `true`. The dedicated "Rebuild SBOMs" toggle is shown only for Golem repos in the UI and is used only for manually triggered scans. Sync-triggered scans pass `rebuild` as `wasUpdated` — whether that repo actually changed during the sync.

### Host Setup (`internal/hostsetup`)
- **Read-only by design.** It probes the machine and reports; it never mutates anything and never shells out to sudo
- Checks whether `/etc/hosts` maps `arcanum` to localhost, and whether `net.ipv4.ip_unprivileged_port_start` lets this user bind the **privileged port the bare URL needs** — `:443` when TLS is on, `:80` otherwise. It never probes `server_port`; the daemon always binds that itself, so it needs no permission check
- **The bare URL also needs a loopback listen address.** The hosts entry maps `arcanum` to `127.0.0.1`, so a daemon configured with `listen_address: 192.168.1.10` is not reachable under that name however cleanly the low port binds. Both the foreground server and `arc daemon install` therefore treat the bare URL as unavailable unless the configured address covers loopback (unset, a wildcard, or loopback itself)
- **It reports capability, not outcome.** A ready result means the name resolves and the kernel would permit the low-port bind, not that the daemon actually acquired it — another service may already own that port. Callers that advertise the bare URL confirm it separately (`arc daemon install` probes `/api/health` on the bare URL and falls back to the configured-port URL unless arcanum itself answers). Those probes go through `internal/health`, whose client trusts arcanum's own CA in addition to the system roots — installing that CA system-wide is best-effort, so a healthy daemon must not be judged dead purely on certificate verification
- When something is missing it returns the exact one-time root commands to run, which the CLI prints
- Applying those changes is left to the separate one-time `scripts/arcanum-host-setup.sh` (run by `task dev`) or to running the printed commands by hand

### UI Theme (`internal/ui`)

The CLI uses a Tokyo Night color palette matching the web dashboard:

| Color | Hex | Usage |
|-------|-----|-------|
| Background Dark | `#1a1b26` | Badge backgrounds |
| Cyan | `#7dcfff` | Links, highlights, ahead status |
| Blue | `#7aa2f7` | Info, behind status |
| Green | `#9ece6a` | Success, clean status |
| Yellow | `#e0af68` | Warnings, uncommitted |
| Red | `#f7768e` | Errors, conflicts |
| Purple | `#bb9af7` | Accents, diverged status |

The web dashboard does not share these constants: it takes its colours from the selected theme in `src/app/lib/themes.ts`, applied as `--arc-*` CSS variables.

The background animation also takes its colours from the theme: each theme defines a base set (`animBase`) used for glyphs, orbs, dust motes and connections, and an accent set (`animAccent`) used for arrival effects (constellation flares, chain lightning, phase shift ripples, soul split tendrils).

#### Performance

- **The animation is the dominant idle cost.** With it on, the dashboard keeps roughly 40% of one main-thread core busy even when nothing changes; with it off the idle cost is near zero. Turn it off in Settings on slower machines.
- **It pauses itself.** The render loop is cancelled when the page is hidden (`visibilitychange`) and resumed when it is shown again. It also stays off when the OS requests reduced motion (`prefers-reduced-motion: reduce`), and follows that setting live.
- **Background polling pauses with it.** The version check (every 60 s) and the repository refresh-status poll (every 30 s) skip their ticks while the page is hidden, and run again whenever the window regains focus or the page becomes visible (`useVisibleInterval`).
- **Views are code-split.** The landing view (Repositories) is eager; Repo detail, Pull Requests, Clusters, Codex, Stats, Achievements and Settings are lazy chunks; all but Stats and Achievements are fetched in the background once the browser is idle. Because the UI is embedded in the server binary, a chunk that no longer exists after an update triggers a single automatic page reload.

### Typography (Settings → Appearance)

Three typographic surfaces are independently configurable (font family + pixel size), persisted in the `appearance` config block and applied live via `AppearanceContext`:

| Surface | Driven by | Applied through |
|---------|-----------|-----------------|
| **Interface** (sans) | `--arc-ui-font`, `--font-size` | `body` font-family + root font size |
| **Code & Output** (mono) | `--arc-code-font`, `--arc-code-font-size` | `MONO_FONT` (CSS var) + output panes |
| **Terminal** | `AppearanceContext` value | xterm.js `fontFamily`/`fontSize` (re-fit on change) |

Tarot cards have their own title font and size (see [Configuration → appearance](/docs/configuration/#appearance)). Families are picked from a curated catalog (`lib/fonts.ts`) of common/system families with fallback stacks; the only bundled font is IM Fell English for Tarot cards. The family dropdowns preview each option rendered in its own font.

### Density (Settings → Appearance)

A global **Compact density** toggle tightens spacing in lists and grids. The selected density (`comfortable` | `compact`) is persisted in the `appearance` config block and applied by `AppearanceContext` as a `data-density` attribute on the document root. Components opt in by consuming the `--arc-density-*` CSS custom properties (defined in `styles/theme.css`) instead of fixed spacing utilities:

| Token | Purpose | comfortable → compact |
|-------|---------|-----------------------|
| `--arc-density-card-pad` | card inner padding | `0.75rem` → `0.5rem` |
| `--arc-density-card-gap` | vertical rhythm between card sections | `0.5rem` → `0.375rem` |
| `--arc-density-grid-gap` | gap between items in lists & grids | `1rem` → `0.625rem` |
| `--arc-density-row-pad` | vertical padding of list/table rows | `0.5rem` → `0.3125rem` |

The override block is theme-agnostic (it touches only spacing tokens, never colours), so density composes with every theme and is tuned to read well within the ≤1500px content float. `RepoCard` is the reference opt-in; per-view grids/rows adopt the same tokens.

### Text ramp & contrast floor

Every theme in `lib/themes.ts` defines a three-step ink ramp. The steps are a
**legibility** ramp, not an opacity ramp — each one is a real colour that must clear
the WCAG floor on its own:

| Token | Role | Floor |
|-------|------|-------|
| `--arc-text-primary` | titles, values, the thing being read | ≥ 4.5:1 on every surface, including `--arc-bg-hover` |
| `--arc-text-secondary` | supporting prose, descriptions | ≥ 4.5:1 on every surface, including `--arc-bg-hover` |
| `--arc-text-muted` | labels, metadata, status text, and repo slugs | ≥ 4.5:1 on every surface, including `--arc-bg-hover` |

`--arc-text-muted` is the *dimmest legal ink*, not "the invisible one". Small type at
9–10px is still body text under WCAG, so muted carries the same 4.5:1 floor as primary.
Accent tokens (`--arc-accent-*`) are held to the 3:1 non-text floor because that is what
they were designed to be: status dots, borders, glyphs and focus rings.

#### An accent is never label ink

That 3:1 tuning is the whole reason for the rule that follows, and it is the constraint
most likely to be rediscovered the hard way:

> **An `--arc-accent-*` token may not paint text.** The moment it spells a word it owes
> 4.5:1, and it was never built to clear that. Hue belongs in the fill, the border and the
> glyph — all non-text, all legitimately at 3:1.

The tempting shape is an accent label on a tint of its own accent:

```html
<!-- wrong: accent text on an alpha tint cannot guarantee text contrast -->
<button class="bg-[var(--arc-accent-purple)]/20 text-[var(--arc-accent-purple)]
               hover:bg-[var(--arc-accent-purple)]/30">Create</button>
```

**Lifting the accent token does not fix this.** That is the first thing anyone tries and
it does not work, because the tint is *derived from* the accent: raise the accent and the
ink and its background rise together, so the ratio barely moves. Measured across the four
surfaces such a control can land on, accent ink on its own tint sat below 4.5:1 in 59 of
128 theme/accent/surface combinations at `/15` and 108 of 128 at `/30`, worst case 2.36:1
— and **hover was always the worst state**, which is exactly backwards, since that is the
moment the user is committing to the click. Those numbers are from *after* the accents
were lifted to the text floor; before it they were 64 and 108. Essentially unchanged,
which is the point.

Two structural changes fix it, and both are needed:

1. **The fill is an opaque `color-mix`, not an alpha tint.** A `/20` tint is transparent,
   so the control's real background is whatever happens to be behind it — a dialog is
   `--arc-bg-deep`, a panel is `--arc-bg-surface`. Contrast that depends on the backdrop
   is unknowable, and unknowable contrast cannot be asserted in a test. Mixing against
   `--arc-bg-surface` makes it deterministic per theme, and `lib/contrast.ts#mixOklab`
   reproduces `color-mix(in oklab, …)` exactly, so a guard computes the colour the browser
   actually paints.
2. **The label is ink from the text ramp.**

Do not hand-write either treatment. Actions and badges compose from
**`lib/controls.ts`** — `accentAction(accent, size)` for controls and `accentBadge(accent)`
for static badges — which is also where the tint percentages live. Those percentages are
not free parameters: hover is the tight one, where 24% is the strongest mix that keeps
*both* the label clear of 4.5:1 and the full-strength border clear of 3:1 against the fill
it encloses. The resting 10% is pinned from the other side, by having to sit a visible
0.05 of OKLab lightness below the hover fill.

Two tests hold the line, and they cover different failures.
`lib/controls.contrast.test.ts` proves the shared vocabulary is legible in every
theme, at rest **and** on hover, and that the border keeps 3:1 both against the fill it
encloses and against the page behind it. That second edge matters more than it sounds:
the resting fill measures 1.00–1.02:1 against the surfaces a button sits on, so the
border is the only thing that defines the control's shape.

The contrast test cannot prove anyone *uses* the vocabulary — so
`lib/accent-ink.guard.test.ts` walks the component sources and fails on any class string
that pairs accent ink with an alpha tint of the same accent, or that paints accent ink
onto `--arc-bg-hover` (the second shape below).

Icon-only sites are exempt — a glyph is a non-text graphic owing 1.4.11's 3:1, not 4.5:1 —
but that exemption is a **rule, not a list**. The guard resolves the JSX element carrying
the class string and reads its content, treating as a glyph only what it can positively
identify as one: tags imported from `lucide-react` in that same file. Everything else is
assumed to render words, so an unfamiliar shape fails the guard rather than slipping past.
This replaced a hand-written allowlist of exact class strings, which had to be extended
every time the scan widened — the same trap as a frozen token list, since a list that must
grow whenever coverage improves will eventually be grown *instead of* the coverage.

The guard scans the whole app rather than a single feature directory, so moving or
adding a component cannot place it outside the check. `lib/controls.ts` is held at
zero violations; any remaining legacy violations elsewhere are recorded as per-file
upper-bound budgets. A new violation fails the guard, while fixing one lowers the budget.

One caveat worth knowing before "fix the rest of them" looks obvious. An accent is still
legal as *untinted* text: since the tokens were lifted, every accent clears 4.5:1 on
`--arc-bg-deep`, `--arc-bg-alt` and `--arc-bg-surface`. It does **not** clear it on
`--arc-bg-hover`: no accent clears that surface in all seven themes, the best being gold
at 4.44:1 and the worst red at 3.46:1 in every theme. So accent-coloured text inside a
row that highlights on hover is a defect too, and a different one from the pattern above.

That rule used to be enforced by *excluding* `bgHover` from the surfaces the palette
guard checked — with a comment admitting the exclusion was "unverified against every
real hover call site". It was wrong: four word-bearing sites did paint accent text in a
hovered container, between 3.47:1 and 4.12:1. The exclusion is now gone, replaced by a
condition derived from source: a token owes 4.5:1 on `--arc-bg-hover` exactly when some
element actually paints words there. A blanket inclusion is not available — with no
accent clearing the surface it would demand a palette change that has nowhere to go.

Deriving it needs to tell a label from an icon, because WCAG does: a glyph is a non-text
graphic at 3:1, a word owes 4.5:1. An icon-only button may use a hover accent that a
text label cannot. So `lib/jsxScan.ts` reads the element's actual content rather than
matching class strings, and anything it cannot positively identify as a graphic counts as
text — an unfamiliar shape fails the guard instead of slipping past it. Adding a single
word to an icon button is enough to make the guard fire.

The same reach applies inside a tinted control. `ACTION_INK` is "the one ink an
accent-tinted control may use", but a *child* can override it. The legal ink set is
derived by measurement and applied to the whole subtree — and it differs by control:
a badge never changes state, so its text only meets the resting fill and
`--arc-text-secondary` is fine there at 5.70:1, while an action's text also meets the
hover fill, where secondary drops to 4.23:1 and only `--arc-text-primary` survives.

**Every tier is measured against `--arc-bg-hover` as well as the three resting surfaces.**
`bgHover` is a state surface, so it is tempting to assume a hovered row swaps its ink to
primary and the dimmer tiers never meet it. That is only true of the ink the hover rule
*names*. A row like

```html
<button class="hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-text-primary)]">
  <span class="text-[var(--arc-text-muted)]">STATUS</span>
```

declares muted explicitly on the child, and an explicit declaration always beats an
inherited one — so the label stays muted while the background lightens underneath it.
That shipped once: the floor held at rest and broke on interaction, which is worse than a
uniform failure because it is invisible in a static screenshot.

#### The guards keep being right about measurement and wrong about scope

Worth stating plainly, because it is systemic rather than incidental: three separate
assertions in `themes.contrast.test.ts` have now computed a correct ratio over the wrong
set of things.

1. A **feature-scoped grep** concluded an accent was "never used as text". Its only
   usage was in `RepoDetailContent.tsx`, outside the scope, and failing.
2. **`bgHover` was excluded** from the surfaces accent text is checked against, with a
   comment admitting the exclusion was unverified. Four word-bearing sites were painting
   accent text there, between 3.47:1 and 4.12:1.
3. **`EXPECTED_TEXT_ACCENTS` froze a token list** to stop the derivation narrowing
   silently. But "these tokens are used as text" is a fact about *usage*, so when the
   last orange text usage was legitimately fixed, the guard called a correct change a
   regression — and the cheapest way to make it green was to leave the defect in place.

The shape is the same each time: an assertion made tractable by narrowing what it looks
at, where the narrowing is a judgement recorded once and never re-checked. The mitigation
is to derive the scope from source and assert the *mechanism* that produces it — that
every scan root still yields files, that the scan still reaches outside any one
directory — rather than freezing a list of expected answers. A frozen list cannot tell
"the scan broke" apart from "the code legitimately changed"; a mechanism test can, and it
is the only one of the two that survives someone fixing a bug.

### Lightness is not the hierarchy channel

This is the constraint most likely to trip up the next person, so it is worth stating
plainly: **the ink ramp can no longer carry hierarchy on its own.**

Once all three tiers clear 4.5:1 on the *lightest* surface text ever lands on, the room
between them collapses. The tightest theme when the floor was set (the since-removed `catppuccin-mocha`) separated its tiers by
`0.049` OKLab L — barely above the `0.04` floor, and close to the limit of what the eye
resolves as two different greys. The ramp is still monotonic and still enforced, but it is
no longer a *visual* ladder.

This is correct, not a regression. Using dimness as a hierarchy device is exactly what
drove muted below the floor in the first place. Hierarchy now lives in **size, weight,
and spacing** — for example, a small uppercase metadata label against a larger,
semibold title — and that reads unambiguously even where two inks are nearly the same value.

The practical rule that follows:

> Do not distinguish `--arc-text-muted` from `--arc-text-secondary` at the **same size and
> weight**. It will read as one flat tier. Change size, weight, or spacing as well — or use
> primary vs muted, which is the only pair with real lightness separation left.

Hierarchy between the steps is still *bounded* in OKLab lightness: each step must sit at
least `0.04` L from its neighbour and the ramp must stay monotonic. That is a floor
against collapse, not a claim that the gap is doing perceptual work. Because light mode
inverts (ink darkens as it gets more prominent), the guard compares gap **magnitude** and
requires both steps to run in the same direction, rather than assuming ink gets lighter.

Raising muted therefore always means re-checking secondary — the ramp is adjusted as a
system, never one token at a time.

`--arc-text-tertiary` is a **deprecated alias** of `--arc-text-muted`. It predates the
contrast work, when muted was too dim to be read and a fourth tier was introduced beneath
it. With muted now legible, a genuine fourth step would sit within noise of its
neighbours, so the alias exists only so existing call sites keep compiling. New code
should use one of the three ramp tokens.

### Accents keep their hue

Six accents were lightened to clear the 3:1 floor on `--arc-bg-hover`. They were scaled in
**linear light**, which moves lightness (and, near the gamut edge, chroma) without moving
hue. That matters because hue is the channel carrying meaning: red reads as danger, green
as success. A red nudged toward orange to win a contrast argument weakens the signal it
exists to carry — and because raising luminance is exactly how you'd do that, a
ratio-only guard would have rewarded it.

`accentRed` and `accentGreen` are therefore pinned per theme against a frozen baseline of
the palette's original upstream hex, with a 5° tolerance in OKLCh. Baselines are per-theme
rather than a universal "green must be green" band because `rose-pine`'s green slot is a
pine teal at ~228° — palette identity, not a bug.

### Hue is necessary but not sufficient: the chroma floor

Pinning hue only closes half the door, because there are two ways to kill a signal colour
and hue drift is the less likely one. Desaturating a red toward grey collapses its chroma
from ~0.16 to ~0.02 while leaving the hue angle essentially where it was, so a hue-only
guard stays green on a colour nobody would call red.

The attack is stronger than it first looks. Scaling the OKLab `a`/`b` axes by a common
factor leaves `atan2(b, a)` **mathematically unchanged**, so a careful desaturation has zero
intrinsic hue drift — measured residuals of 0.09–2.7° are sRGB gamut clipping and nothing
else. Against the shipped palettes there is no theme in which hue-pinning alone catches it.
(An earlier version of this note claimed "five of eight", measured with a cruder
desaturation that introduced real hue shift; the honest number is all of them.)

`MIN_SIGNAL_CHROMA` (0.05) is the absolute floor for the signal tier. It sits below every
shipped signal accent — the lowest was the since-removed `nord`'s green at 0.075 — and well above where a
washed-out one lands (0.006–0.029).

### Why the chroma guard has two shapes

The absolute floor deliberately covers **only** `accentRed` and `accentGreen`. That
asymmetry is a decision, not an oversight, and the reason is that the brand tier cannot
take an absolute floor at all:

| | | chroma |
|---|---|---|
| `gruvbox-dark` (since removed) | `accentBlue` `#87aa9c` | 0.043 |
| `arcanum` | `accentCyan` `#8fb8c4` | 0.047 |

Both are legitimately below 0.05. They are muted-by-design palette identity, not defects.
Lowering the constant to admit them would put it around 0.04 — *inside* the band a
desaturation attack lands in — so it would guard nothing while looking like it did.

`MIN_CHROMA_RETENTION` (0.5) covers all seven hue-pinned tokens instead, by measuring each
against **its own** frozen baseline rather than against a global constant. A low-chroma
palette colour is compared to the low-chroma value it shipped as, so it passes at 100%
retention, while any token washed toward grey fails regardless of where it started. The
threshold comes from the measured distribution: worst *legitimate* retention is 57.8%
(the since-removed `dracula`'s red, whose lift is pinned at R=255 so the luminance gain has to come out of
chroma), and the strongest attack tops out at 16.7% across all token-instances measured at the time (56, across the eight themes then shipped).

So the two tiers are guarded differently on purpose:

- **signal** (`accentRed`, `accentGreen`) — hue pinned, plus an absolute chroma floor,
  because a red must be colourful in its own right to read as failure.
- **brand** (blue, cyan, purple, gold, orange) — hue pinned, plus relative chroma
  retention. These are categorical rather than semantic, so what matters is that they do
  not drift from what was designed, not that they hit some universal saturation.

Both tiers are declared in one `ACCENT_GUARD_TIERS` registry that the hue and chroma guards
both iterate, so a token cannot be hue-pinned without also being chroma-pinned — that
relationship is structural, with no assertion to forget. Adding a *tier* is the case a
registry can't cover by itself, so the set of chroma-guarded tokens is additionally checked
against every `*_HUE_BASELINE` table found by reading this test file's own source. A new
hue-guarded tier with no chroma counterpart fails that check.

That trick is worth reusing. Several guards here derive their scope by parsing source
(`deriveTextAccentTokens`, `deriveStatusDotTokens`) rather than restating a hand-written
list, because a guard whose scope is authored by the same person as the code it guards
tends to share the blind spot. A coverage assertion is only meaningful when the two sides
are produced independently: comparing a list to itself always passes.

The general rule this is an instance of: **whenever a guard constrains one channel, check
whether the other channels can be traded away to satisfy it** — the same trap as
`MIN_HOVER_STEP` below. And when a constant would need to be weakened to fit a legitimate
outlier, that is usually a sign the quantity should be measured relative to a per-item
baseline rather than absolutely.

There is a related subtlety in `oklchHue` itself. A grey has no hue, so the function returns
`NaN` rather than a sentinel angle. It used to return `0`, which was a latent hole: `0` is a
real angle, and two baselines shipped at the time sat within the tolerance of it (the since-removed `catppuccin-mocha` red
at 2.8°, `rose-pine` red at 4.2°). A fully desaturated accent in those two themes measured as
*on-hue* and passed. `NaN` propagates through `hueDistance` and fails every comparison, so the
achromatic case now fails closed wherever a future baseline happens to land. If you write a
helper that returns a placeholder for an undefined input, check what that placeholder compares
equal to.

All of this is enforced, not documented-and-hoped: `lib/themes.contrast.test.ts` is a
table-driven test that computes real WCAG ratios for every
(theme × text token × surface) and (theme × accent × surface) pair using the colour maths
in `lib/contrast.ts`. Adding a theme, darkening any ink, or shifting a signal accent's hue
fails the suite.

It also pins `--arc-bg-hover` itself: `MIN_HOVER_STEP` requires the hover surface to stay
perceptibly distinct from `--arc-bg-surface`. Without it, the cheapest way to fix a future
contrast failure would be to slide `bgHover` toward `bgSurface` until the numbers pass —
which "fixes" the test by deleting a hover state nobody can see.

### Focus ring

Focus is drawn with the themed `--ring` token, never with a hardcoded accent. `--ring`
resolves to the theme's `--arc-text-primary`, which is the only value guaranteed to clear
3:1 against all four background tokens in every theme *and* guaranteed not to collide with
the accent tint a focused control is already wearing (on cyan-leaning themes an
accent-coloured ring disappears into the control it is supposed to be marking).

Two rules cooperate in `styles/theme.css`: the `@layer base` `*` rule sets the default
outline **colour** for the whole app (`outline-ring`, at full strength — not `/50`), and
the `:focus-visible` rule supplies the 2px width and 2px offset via `var(--ring)`. A
component that draws its own outline width inherits the same ring colour automatically.

## Build Pipeline

```
gol build pnpm arcanum --local  →  install + Vite build + vitest coverage
gol build go arcanum --local    →  Go tests + //go:embed → single binary
task install-arcanum               →  Copies to ~/bin/arc + generates completion
```

Both Golem builders use the mise-pinned host toolchain by default. Containerized
builders remain available with `task build-arcanum LOCAL_BUILD_ARG=`.

`internal/server/dist/` is git-ignored, so on a fresh clone the frontend must be built before the Go code that embeds it (`//go:embed all:dist`) will compile. `task build-arcanum` does the two in order.

## Frontend Architecture

- **React 19** with TypeScript
- **Tailwind CSS 4** (utility-first, themed through `--arc-*` variables)
- **@loom/ui** — shared shadcn/ui components built on Radix primitives, extracted into a workspace package
- **@loom/utils** — Shared `cn()` utility (clsx + tailwind-merge)
- **Vite 8** for dev server and production builds
- **Sonner** for toast notifications
- **react-dnd** for drag-and-drop repo card ordering
- **xterm.js** for the interactive terminal

### App Shell (header navigation + panel)

The UI is organised around a persistent **application shell** rather than a single
scrolling page. The shell is one floating glass panel hovering over the
`BackgroundAnimation`, with all navigation in its header:

- An **in-panel header**, left to right: the Arcanum sigil (a link home, with the
  build version as its tooltip), the active destination title and a contextual
  count/subtitle, a **status slot** (the running docs server appears here with its
  Stop button), then the **primary navigation**, a shared search box, and the
  notification bell. The navigation (`Dock.tsx`) is an **icon-only** horizontal
  row with one icon per top-level **destination**, a divider, and **Settings**.
  The active destination shows a cyan highlight pill plus a run-indicator bar
  beneath it. Because items are icon-only, every control carries an `aria-label`
  and `title` tooltip so its accessible name is the destination label.
- A **floating content panel** that renders the active destination route. The
  panel is **centered** and stays a **capped narrow float** (default
  ~1500px) rather than filling the screen, so 1440p/4K/ultrawide displays get
  large balanced gutters that reveal the background animation while windowed
  laptops still fill comfortably. The panel is **frosted glass**
  (`.arc-glass-content`). The
  glassiness is tuned in one place via the `--arc-glass-*` variables in
  `src/styles/theme.css`; destination view roots are transparent so the panel's
  single frosted layer shows through them.

Destinations are **route-driven** via a single registry
(`src/app/shell/destinations.ts`). Each entry is
`{ id, path, label, icon, end?, isAvailable?(ctx) }`. Adding a new
top-level destination is intentionally trivial: append an entry to
`DESTINATIONS` and add a matching `<Route>` in `App.tsx` — the dock, header
title, and active-state highlighting all derive from the registry, so no shell
code changes are required. The `isAvailable` predicate gates a destination on
installed plugins and hides it from the dock entirely when unavailable. The dock
and routing both use `dockDestinations()`, the list of available destinations.

The current destinations are **Repositories** (`/`, the dashboard),
**Pull Requests** (`/pull-requests`), [**Familiars**]({{< relref "/docs/plugins/familiars" >}}) (`/familiars`), **Clusters** (`/clusters`),
**Codex** (`/codex`, the plugin manager), **Stats** (`/stats`, feature
usage, errors and cantrip runs recorded on this machine) and **Achievements**
(`/achievements`, the golem achievements of one repository). Achievements is in
the dock once a tracked repository is built with golem. Its route exists whether
or not the dock shows it (`isRouted`), so a link to it resolves. Both need the
`achievements` aspect: turned off, there is no tile and no route. A golem
repository's page lists the same achievements in its **Achievements** tab, under
the same condition.

Achievements is three pieces that change apart: the hook `useAchievements`
(`views/useAchievements.ts`) gets the achievements of a repository over a
period, the view `AchievementsView` chooses the repository and the period and
keeps both in the address (`?repo=<id>&days=<n>`; the repository tab,
`RepoAchievementsTab`, has only the period, which it first takes from
`days` in the address, where the **See all** link under **Golem stats** puts
it; both draw the period and its
states with `views/achievementParts.tsx`, which also keeps the selected badge
in the address as `badge=<id>`), and the skin slot
`achievementList` draws the typed list it is handed, as the trophy case
(`skins/ledger/TrophyCase.tsx`, compact on the repository tab). Only Ledger
registers that slot, so every skin draws the same trophy case. What it counts,
filters and sorts is in `lib/trophyCase.ts`, apart from the drawing.
**Settings** (`/settings`) is a full-page destination reached via the navigation's gear
(after the destination divider) as a `NavLink`. **Codex** is its own
top-level dock destination rendering `CodexView` (Runes / Aspects / Cantrips); it
is no longer a sub-section of Settings. A view publishes a header title override
(and subtitle/search visibility) via `useTopbar`, which is how the Settings page
sets its own title even though it is not a primary dock destination.

Settings also turns on the shared header search. While a query is set, matches
from every section are listed together under their section titles, whatever the
rail had selected; clearing it returns to that section. Matching is a
case-insensitive substring test over what a setting renders and the titles
around it, so a new setting only needs marking with `searchable()` (and a titled
block with `searchGroup()`) from `components/settingsSearch.ts`.

Pressing **Escape** from any destination returns to the home screen (`/`),
mirroring a click on the dock's Arcanum sigil. This global shortcut
(`hooks/useEscapeToHome.ts`) yields to higher-priority handlers — it does nothing
when a dialog/menu/popover is open, when the event was already handled, when a
text field is focused, or when already at `/`.

Selecting a repository card opens its detail as a **full-page route**
(`/repo/:repoId`) rather than a side drawer: it replaces the Repositories grid
in the content area, the same way the other destinations do. The active tab is
deep-linkable via the `?tab=` query param (e.g. `?tab=security`; an unknown or unavailable tab id shows Overview), the "run in
terminal" cantrip passes its transient command through router navigation state
(so it stays out of the URL), and the rail keeps **Repositories** highlighted
(the registry falls back to the root for any unmatched path). Closing the detail
returns to `/` via the Back affordance, browser Back, or Escape. The detail view
publishes the repo name as its header title via `useTopbar`.

Destinations whose content splits into sub-sections render a **secondary nav
column** inside the content panel using the shared `shell/SecondaryRail.tsx`
component. It is a Radix-`Tabs`-backed vertical rail (`SecondaryNavItem[]` of
`{ id, label, icon, accent? }`) that mirrors the dock's active treatment — left
accent bar + highlight pill on the active item, per-item accent colour, and
labels that collapse to icon-only below the `lg` breakpoint. It is used inside a
`<Tabs orientation="vertical">` laid out `flex flex-row`, with one
`<TabsContent>` per item to its right. **Settings** (General, Repositories,
Appearance, Pull Requests, Updates, Notifications),
**Codex** (Runes, Aspects, Cantrips — the standalone `/codex` destination),
**Clusters** (Overview, Deploys,
Health, Output), and the **repo detail** view (Overview, Terminal,
Golem when present, Security, Achievements when present) all use this pattern; Clusters and the
repo detail view drive it as a *controlled* `Tabs` (the repo detail tab is bound
to the `?tab=` query param).

| Shell module | Description |
|--------------|-------------|
| `shell/skinnedNav.tsx` | `ShellDock` / `ShellRail`: render the `dock` and `secondaryRail` skin slots, holding their space while the code loads |
| `shell/destinations.ts` | Destination registry + `dockDestinations()` / `resolveActiveDestination()` (pure, unit-tested) |
| `shell/ShellContext.tsx` | `ShellProvider` / `useShell` / `useTopbar` / `TopbarActions` — shares the search query and the per-destination header metadata (title override, subtitle, search visibility), and lets a view render its own actions in the header |
| `shell/AppShell.tsx` | Composes the in-panel header, navigation, and routed content (centered, capped floating panel); derives the active title from the pathname |
| `shell/Dock.tsx` | Ledger's `dock`: icon-only header navigation with active highlight + run-indicator; Settings link (routed `/settings`) last, after a divider |
| `shell/SecondaryRail.tsx` | Ledger's `secondaryRail`: shared Radix-`Tabs`-backed vertical sub-section rail (`SecondaryNavItem[]`); reused by Settings, Codex, Clusters, and the repo detail view |
| `shell/PanelHeader.tsx` | Minimalist in-panel header (title, subtitle, the active view's actions, search, notification bell) |
| `views/useRepoWorkspace.ts` | Owns all Repositories dashboard state and handlers |
| `views/RepositoriesView.tsx` | The Repositories destination: Sync All, Scan and Fleet in the header beside the counts, filter and sort as icon buttons on the first section line, then the repo card grids |
| `views/PullRequestsView.tsx` / `ClustersView.tsx` / `CodexView.tsx` / `StatsView.tsx` / `SettingsView.tsx` / `RepoDetailView.tsx` | Full-page destination views (formerly Sheet/Dialog panes) |

### Skins

A skin is the overall look of the dashboard, separate from the colour theme ([ADR 017](/docs/adrs/017-app-skins/)). The active one is set as `data-skin` on the document root, where its stylesheet (`styles/skins/<id>.css`) styles the primitives in `app/skins/primitives/`. Where the layout differs, a view renders a slot, and the skin supplies the component; Ledger fills any slot a skin leaves out. Tarot fills all of them. See [Adding a skin](/docs/contributing/#adding-a-skin).

The header above describes the Ledger dock. The Tarot dock is a fan of small numbered paper cards, and its rail items are paper strips.

The `codexCatalog` slot also lays out the Codex page. Ledger shows Runes, Aspects and Cantrips one at a time behind a rail; Tarot has no rail and shows them together, and gives a red rim to any cantrip that asks for confirmation.

| Slot | Rendered by | Ledger | Tarot |
|------|-------------|--------|-------|
| `dock` | `shell/skinnedNav.tsx` | `shell/Dock.tsx` | `skins/tarot/Dock.tsx` |
| `secondaryRail` | `shell/skinnedNav.tsx` | `shell/SecondaryRail.tsx` | `skins/tarot/SecondaryRail.tsx` |
| `repoCard` | `views/RepositoriesView.tsx` | `components/RepoCard.tsx` | `components/RepoCardTarot.tsx` |
| `deckSummary` | `views/RepositoriesView.tsx` | `skins/ledger/DeckSummary.tsx` (empty) | `skins/tarot/DeckSummary.tsx` |
| `pullRequestList` | `views/PullRequestsView.tsx` | `skins/ledger/PullRequestList.tsx` | `skins/tarot/PullRequestList.tsx` |
| `clusterOverview` | `views/ClustersView.tsx` | `components/cluster/ClusterOverview.tsx` | `skins/tarot/ClusterOverview.tsx` |
| `codexCatalog` | `views/CodexView.tsx` | `skins/ledger/CodexCatalog.tsx` | `skins/tarot/CodexCatalog.tsx` |
| `golemStats` | `components/GolemStatsPanel.tsx` | `skins/ledger/StatsBoard.tsx` | `skins/tarot/StatsBoard.tsx` |

### Workspace Packages

The frontend uses a pnpm workspace monorepo within `projects/arcanum/`:

```
packages/
├── ui/          # @loom/ui — all shadcn/ui components (consumed via workspace:*)
└── utils/       # @loom/utils — cn() helper function
```

Components are imported individually: `import { Button } from "@loom/ui/button"`. This enables the future standalone Loom app to share the same visual identity without code duplication.

### Key Components

| Component | Description |
|-----------|-------------|
| `App.tsx` | Router + shell host: wires `ShellProvider`, the `AppShell`, destination routes (including Settings at `/settings` and the full-page repo detail at `/repo/:repoId`), and cross-cutting overlays (Amend, Fleet, release notes) |
| `RepoCard.tsx` | Repository card with status badge, git metrics, action buttons (pull, refresh, terminal, pin) |
| `RepoDetailContent.tsx` | Presentational repo detail with a vertical `SecondaryRail` of sub-sections (Overview, Terminal, Golem when present, Security, Achievements when the repo has golem and the `achievements` aspect is on; the Overview also shows the saved golem run stats for golem repos); rendered full-page by the `/repo/:repoId` route via `views/RepoDetailView.tsx`. Active tab is driven by the `?tab=` query param with module-level last-tab memory across repo switches |
| `SessionOutputPane.tsx` | Reusable output renderer with ANSI conversion, collapsible long output, loading skeleton, and clear button |
| `SettingsContent.tsx` | Tabbed settings UI (General, Repositories, Appearance, PR Display, Notifications) with auto-save via API; rendered full-page by the `/settings` route via `views/SettingsView.tsx` |
| `BackgroundAnimation.tsx` | Canvas-based "Arcane Network" animation with 9 toggleable layers (glyphs, connections, dust motes, orbs, 5 arrival effects) and 3 colour palette presets |
| `notifications/NotificationBell.tsx` | In-panel header bell icon with unread badge and popover toggle |
| `notifications/NotificationPanel.tsx` | GitHub-style unfiltered notification list, IntersectionObserver auto-mark-read, severity icons |

| Hook / Utility | Description |
|----------------|-------------|
| `hooks/useSessionOutput.ts` | Custom hook encapsulating session lifecycle — load, seed, expand/collapse, auto-scroll, scroll position save/restore, clear |
| `hooks/useNotifications.ts` | Notification lifecycle hook — REST fetch, WebSocket push with auto-reconnect, reducer state, toast + browser notifications |
| `lib/session-output.ts` | Pure functions: entry-to-output conversion with date separators and collapsible regions, line colour mapping, date formatting |
| `lib/command-stream.ts` | SSE command streaming utility — shared fetch/parse/callback logic for all tabs |
| `lib/notification-types.ts` | Notification data model, category utilities, relative time formatting |
| `context/SessionContext.tsx` | React Context + `useReducer` for per-repo session state; `useSession(repoId)` hook provides load/append/clear |
| `context/NotificationContext.tsx` | React Context for notifications; `useNotificationContext()` provides state + actions to any component |
| `api/notifications.ts` | Typed REST client for notification CRUD and preferences endpoints |

The API client (`src/app/api/client.ts`) provides typed functions for each endpoint. Sort preferences, animation layer settings, and colour palette preset persist to `localStorage`. The last-selected detail pane tab persists in module-level state across repo switches.

In development, Vite proxies `/api` requests to the Go backend (configured in `vite.config.ts`), allowing hot module reloading while still hitting the real API.
