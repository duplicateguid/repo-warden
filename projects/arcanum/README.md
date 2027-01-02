# Arcanum — Git Repository Manager

A CLI tool (`arc`) and web dashboard for managing all your cloned git repositories from one place.

## Features

- **Scan** — Recursively discover git repos under any directory
- **Status** — See branch, ahead/behind, uncommitted changes for all tracked repos
- **Pull** — Pull one or all tracked repos in one command
- **Refresh** — Fetch all remotes and fast-forward eligible branches across all repos
- **Sync** — Context-aware fast-forward, merged-branch cleanup, or rebase and push, with an opt-in AI agent for rebase conflicts
- **Web Dashboard** — Visual dashboard with search, filtering (by status, needs-attention, pending PRs), sorting, pinning, and drag-and-drop reordering
- **Styles** — Tarot (default: paper panels, framed cards with a per-repo sigil and an editable or AI-suggested label) or Ledger (flat panels, wide cards), across every tab
- **Views** — Repositories, pull requests, clusters, Codex (plugin registry), stats, settings, and a per-repo page with terminal and security tabs
- **Cantrip palette** — Ctrl+K (Cmd+K) from anywhere, with a chip showing the target repo
- **Themes** — Tokyo Night, Neon Arcana, Ember & Obsidian, Synthwave, Rosé Pine, Arcanum, and a light theme
- **Worktrees** — Linked git worktrees are grouped under their parent repo, with a count badge, per-worktree status, and remove/prune from the detail pane
- **Settings UI** — Configure terminal emulator, refresh interval, scan roots, appearance, and animation layers from the dashboard, with search across all settings
- **Background Animation** — Arcane Network canvas animation with toggleable layers
- **Daemon** — On Linux, run as a systemd service for always-on access

## Quick Start

```bash
# From the repo root, provision the pinned Go, Node, pnpm, and jq toolchain,
# then lint, test and build through Golem's local frontend and Go builders.
task setup
task build-arcanum
task install-arcanum   # installs ./artifacts/projects/arcanum/arc to ~/bin

# Scan for repositories
arc scan ~/projects

# Check status of all tracked repos
arc status

# Pull all tracked repos
arc pull --all

# Refresh all branches (fetch + fast-forward)
arc refresh

# Launch web dashboard (Linux: sets up trusted HTTPS, runs in background)
arc daemon install
# Open https://arcanum, once the local name is set up
```

The tasks above are for Linux. macOS has no service: use `arc tls trust` and `arc daemon foreground`; see [Platform support](../../docs/content/docs/getting-started/platform-support.md).

## Architecture

Single Go binary with an embedded React frontend. UI components are extracted into workspace packages for reuse.

```
main.go                   # CLI entry point (cobra)
cmd/                      # CLI commands (scan, status, pull, sync, daemon, ...)
internal/
  agentcli/               # AI CLI (claude | copilot) invocation
  atomicfile/             # Crash-safe file replacement
  auth/                   # Auth token, Host and Origin checks
  cantrip/                # Cantrip plugin execution
  cluster/                # Kubernetes cluster aspect
  codex/                  # Plugin registry management
  config/                 # YAML config (~/.config/arcanum/config.yaml)
  copilotmodels/          # Copilot model discovery
  daemon/                 # Systemd user service management
  docserver/              # `hugo serve` for a repo's docs
  git/                    # Git operations (shells out to git)
  github/                 # GitHub API integration
  golemstats/             # Golem build statistics
  health/                 # Daemon health probe
  hostsetup/              # Hostname + privileged-port readiness checks
  notification/           # Real-time notification system
  parallel/               # Bounded worker pool for per-repo work
  plugin/                 # Plugin discovery, manifests, lifecycle
  rebaseassist/           # AI agent for a sync's stopped rebase
  refresh/                # Fetch remotes + fast-forward branches
  repolabel/              # Tarot card labels (typed or AI-suggested)
  repolock/               # One change at a time to a repository
  scanner/                # Filesystem repo discovery
  scheduler/              # Periodic auto-refresh timer
  security/               # CVE scanning and fixing
  server/                 # HTTP server + REST API + embedded frontend
  session/                # Terminal session persistence
  shellenv/               # Shell used to run commands
  terminal/               # Terminal emulator integration
  tls/                    # TLS certificate management
  ui/                     # Tokyo Night lipgloss theme
  updater/                # Self-update from GitHub releases
  usage/                  # Local usage stats
packages/
  ui/                     # @loom/ui — 14 shared shadcn/ui components
  utils/                  # @loom/utils — cn() class merging utility
src/                      # React + Tailwind frontend
  app/App.tsx             # Main dashboard (search, filter, sort, pin, drag-and-drop)
  app/api/                # Typed API client, one file per domain; import from client.ts
  app/components/         # RepoCard, RepoCardTarot, SettingsContent, BackgroundAnimation
```

### CLI Commands

| Command | Description |
|---------|-------------|
| `arc scan <path>` | Discover git repos under a directory |
| `arc status` | Show status of all tracked repos |
| `arc pull [name] [--all]` | Pull one or all repos |
| `arc refresh [name] [--dry-run]` | Fetch remotes and fast-forward all eligible branches |
| `arc sync [name] [--all] [--dry-run]` | Context-aware sync (may rebase and push) |
| `arc amend` | Stage all changes, amend the last commit, and force push |
| `arc ssh` | Switch `origin` from HTTPS to SSH |
| `arc pr [repo-name]` | GitHub PR status for tracked repos |
| `arc cantrip` / `rune` / `aspect` / `codex` | Manage plugins |
| `arc tls` | Manage TLS certificates |
| `arc update [--version X]` | Update arc to a release |
| `arc daemon foreground [-p PORT]` | Run web dashboard in foreground (default: port 8420) |
| `arc daemon <sub>` | Linux only: manage the systemd service (install, remove, start, stop, restart, refresh-env, logs) |

### REST API

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/repos` | GET | List all tracked repos with status |
| `/api/repos/:id/status` | GET | Single repo status |
| `/api/repos/:id/pull` | POST | Pull a repo |
| `/api/repos/:id/sync` | POST | Smart-sync a repo; `{"retryRebase": true}` gives a conflict to an agent again |
| `/api/repos/:id/rebase-assist` | GET | The repo's assisted rebase job, or `{}` |
| `/api/repos/:id/rebase-assist` | DELETE | Cancel the agent; 202, or 404 when none is at work |
| `/api/repos/:id/fetch` | POST | Fetch all remotes for a repo |
| `/api/repos/:id/refresh-branches` | POST | Fetch + fast-forward all branches |
| `/api/repos/:id/terminal` | POST | Open terminal in a repo directory |
| `/api/repos/:id/open-in-editor` | POST | Open a repo, or a file in it, in the editor |
| `/api/repos/:id/worktrees/open-in-editor` | POST | Open one of the repo's worktrees in the editor |
| `/api/scan` | POST | Trigger a scan (`{"path": "..."}`) |
| `/api/config` | GET | Get config |
| `/api/config` | PUT | Update config (partial) |
| `/api/refresh-status` | GET | Auto-refresh scheduler status |
| `/api/refresh` | POST | Smart-sync all repos now |
| `/api/version` | GET | Get the running binary version and the platform's capabilities |
| `/api/version/changelog` | GET | Get release notes for a tag (defaults to current version) |
| `/api/update` | POST | Force an update check and download the latest release; 409 where the server cannot update itself (macOS) |

### Development

For frontend development with hot reload (uses the mise-pinned Node/pnpm
toolchain — run `task setup` once from the repo root to provision it):

```bash
cd projects/arcanum
pnpm install && pnpm build  # once: go:embed needs internal/server/dist

# Terminal 1: Start Go backend
go run . daemon foreground

# Terminal 2: Start Vite dev server (proxies /api to Go backend)
cd projects/arcanum
pnpm dev
# Open http://localhost:5173
```

The dev server forwards only `/api`, and its page carries no auth token, so authenticated API
calls, the terminal and live notifications do not work there. If a page on the dev server calls
the daemon directly (cross-origin), start the backend with
`ARCANUM_DEV_ORIGIN=http://localhost:5173 go run . daemon foreground`. That origin can then read
the auth token and open a terminal.

### Config

Stored at `~/.config/arcanum/config.yaml`:

```yaml
repos:
  - /home/user/projects/my-repo
  - /home/user/work/api-service
scan_roots:
  - /home/user/projects
pinned_repos:
  - home-user-projects-my-repo
auto_sync_excluded_repos:   # repo IDs skipped by auto-sync and "Sync all"
  - home-user-work-api-service
server_port: 8420
refresh_interval: 30
daily_scan: true         # background security scan of what has none from the last 24 hours
assisted_rebase: false   # an agent resolves a sync's rebase conflicts
jobs:
  enabled: true          # with pueue installed, run work in background jobs that outlive the page and the server
terminal_emulator: ghostty
editor: code             # opens files and repositories; empty = $VISUAL, then $EDITOR
agent_cli: claude        # AI CLI for agent workflows (Fix CVEs, assisted rebase): claude | copilot
claude:
  model: default         # passed to `claude --model`; default = the CLI's own choice
copilot:
  model: claude-opus-5   # used when agent_cli is copilot
```

Every `refresh_interval` minutes the dashboard server runs the same smart sync as `arc sync --all`,
which can rebase and push task branches and delete merged ones (a merged branch that may have unpushed commits is kept). Set it to `0` to turn that off. A change applies without a restart.

A rebase that conflicts is aborted. With `assisted_rebase: true` (off by default, also a toggle in
Settings) the server instead leaves it stopped and has the `agent_cli`, with every tool approved,
resolve it in your working tree. The result is checked, then force pushed with a lease, or the rebase
is rolled back. `arc sync` always aborts. See
[Assisted rebase](../../docs/content/docs/cli-reference/sync.md#assisted-rebase).

With `worktree_auto_prune: true` (off by default, also a toggle in Settings) each of those syncs, and
`arc sync`, then removes landed and orphaned worktrees. A removed worktree takes its git-ignored files
(build output, a local `.env`) with it.

With `daily_scan: true` (the default, also a toggle in Settings) the server scans, in the background,
each repository that has no security scan from the last 24 hours. These scans give way to any other,
do not rebuild SBOMs that exist, and on Linux run at low CPU and I/O priority.

`auto_sync_excluded_repos` lists repo IDs (same ID format as `pinned_repos`) that are frozen:
they are skipped by the scheduled auto-sync and by manual "Sync all", and reported as skipped
with the detail "excluded from auto-sync". Syncing a single repo explicitly still works.
