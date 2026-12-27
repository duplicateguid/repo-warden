+++
title = "Contributing"
description = "Development setup, build system, and conventions."
icon = "handshake"
draft = false
toc = true
weight = 500
+++

Thank you for your interest in contributing to Arcanum! This guide covers the development workflow and conventions.

## Repository Structure

```
arcanum/
├── projects/arcanum/       # The Arcanum application
│   ├── main.go             # Go entry point (package main)
│   ├── cmd/                # CLI commands (cobra)
│   │   ├── root.go         # Root command, version vars
│   │   ├── scan.go         # arc scan
│   │   ├── status.go       # arc status
│   │   ├── pull.go         # arc pull
│   │   ├── refresh.go      # arc refresh
│   │   ├── sync.go         # arc sync (also amend, pr, ssh, tls, update, plugin commands)
│   │   ├── daemon_foreground.go # arc daemon foreground (logging + service-aware)
│   │   └── daemon.go       # arc daemon {install,remove,start,stop,restart,logs}
│   ├── internal/
│   │   ├── agentcli/       # AI CLI (claude | copilot) invocation
│   │   ├── auth/           # TLS certificate and auth utilities
│   │   ├── cantrip/        # Cantrip plugin execution
│   │   ├── cluster/        # Kubernetes cluster aspect
│   │   ├── codex/          # Plugin registry management
│   │   ├── config/         # YAML config load/save
│   │   ├── copilotmodels/  # Copilot model discovery
│   │   ├── daemon/         # Systemd user service management
│   │   ├── docserver/      # hugo serve for a repo's docs
│   │   ├── git/            # Git operations (shells out to git)
│   │   ├── github/         # GitHub API integration
│   │   ├── golemstats/     # Golem build statistics
│   │   ├── health/         # Daemon health probe
│   │   ├── hostsetup/      # Hostname + privileged-port readiness checks
│   │   ├── notification/   # Real-time notification system
│   │   ├── parallel/       # Bounded worker pool for per-repo work
│   │   ├── plugin/         # Plugin discovery, manifests, lifecycle
│   │   ├── refresh/        # Fetch remotes + fast-forward branches
│   │   ├── repolabel/      # Tarot card labels (typed or AI-suggested)
│   │   ├── scanner/        # .git directory discovery
│   │   ├── scheduler/      # Periodic auto-refresh timer
│   │   ├── security/       # CSP and security middleware
│   │   ├── server/         # Chi HTTP server + REST API + embedded frontend
│   │   ├── session/        # Terminal session persistence
│   │   ├── shellenv/       # Shell used to run commands
│   │   ├── terminal/       # Terminal emulator integration
│   │   ├── tls/            # TLS certificate management
│   │   ├── ui/             # Tokyo Night lipgloss theme for CLI
│   │   ├── updater/        # Self-update from GitHub releases
│   │   └── usage/          # Local usage stats
│   ├── packages/           # Shared workspace packages (pnpm workspace)
│   │   ├── ui/             # @loom/ui — 48 shadcn/ui components
│   │   └── utils/          # @loom/utils — cn() utility
│   ├── src/                # React + Tailwind frontend
│   │   ├── app/
│   │   │   ├── App.tsx     # Main React component
│   │   │   ├── api/        # Typed API client
│   │   │   └── components/ # RepoCard, SettingsContent, BackgroundAnimation
│   │   └── styles/         # CSS, Tailwind config, theme variables
│   ├── package.json        # Node dependencies (pnpm)
│   ├── pnpm-workspace.yaml # Workspace definition
│   └── vite.config.ts      # Vite build config
├── docs/                   # Hugo documentation site (this site)
├── plugins/                # Plugin definitions
├── taskfile.yml            # Build orchestration
└── version.yaml            # Semantic version (used by golem)
```

## Development Setup

### Prerequisites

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

### Clone and Build

```bash
git clone git@github.com:duplicateguid/repo-warden.git arcanum
cd arcanum
task setup          # provision the pinned toolchain via mise (first time only)
task build-arcanum  # lint, test and build without replacing the installed arc
```

**`task setup` must be run once after cloning; the build does not run it for you.** Only `reset-frontend` depends on `setup`. The setup task trusts the repo `mise.toml`, installs the pinned tool versions, and runs a quick environment check (see [Troubleshooting](#troubleshooting)).

`task host-setup` *does* run automatically as part of `task dev`. It is the only step that can ask for your password, and only the first time on a given machine. It runs at the *end* of `task dev`, after the build has succeeded and the user service is up, so nothing privileged happens on the back of a build that failed.

### Frontend Hot Reload

For iterating on the web dashboard, run the Go backend and Vite dev server separately. On a fresh clone, run `task build-arcanum` (or `pnpm install && pnpm build` in `projects/arcanum`) first: the Go code embeds `internal/server/dist` and does not compile without it.

```bash
# Terminal 1 — Go backend (API on :8420)
cd projects/arcanum
go run . daemon foreground

# Terminal 2 — Vite dev server (UI on :5173, proxies /api → :8420)
cd projects/arcanum
pnpm dev
```

Open [http://localhost:5173](http://localhost:5173) for live-reloading frontend development.

The dev server forwards only `/api`, and the page it serves carries no auth token, so authenticated API calls, the terminal and live notifications do not work at `:5173`. Use the dashboard served by the daemon to check those.

The daemon does not trust the dev server's origin by default. If a page on the dev server calls the daemon directly (cross-origin), start the backend with the origin allowed:

```bash
ARCANUM_DEV_ORIGIN=http://localhost:5173 go run . daemon foreground
```

While it is set, whatever is served at that origin can read the auth token and open a terminal.

### Backend Only

For CLI-only changes, you can skip rebuilding the frontend, provided `internal/server/dist` already exists from an earlier build:

```bash
cd projects/arcanum
go run . status    # Run directly
go run . scan ~/Git
```

## Build System

Arcanum uses a multi-stage build:

1. **`gol build pnpm arcanum --local`** — installs the locked frontend dependencies, type-checks, compiles React to `internal/server/dist/`, and runs the vitest suite with coverage
2. **`gol build go arcanum --local`** — tests the backend and compiles a single binary with `//go:embed all:dist`
3. **`task install-arcanum`** — Copies binary to `~/bin/arc`, generates bash completion

`task build-arcanum` runs the first two stages only. `task dev` stops the user
service, runs all three, reinstalls or restarts the service, and runs
`task host-setup`. Both builders use the mise-pinned host toolchain by default.

### Build execution

The frontend is embedded into the Go binary via `//go:embed all:dist`, so the two
build seams run **in order** in `task build-arcanum`:

```
clean-project → gol build pnpm arcanum --local
              → gol build go arcanum --local → stage frontend lcov
```

Golem runs the commands from `projects/arcanum` through the mise-pinned
toolchain. The frontend lcov is staged last and prefixed with `projects/arcanum/`
so its paths resolve from the repository root.
Run `task setup` once after cloning to provision Go, Node, pnpm, and jq. To use
containerized builders instead, run `task build-arcanum LOCAL_BUILD_ARG=`.

### Key Taskfile Commands

| Command | Description |
|---------|-------------|
| `task setup` | Provision the pinned toolchain (go, node, pnpm, jq) via mise — run once after cloning |
| `task doctor` | Diagnose toolchain/environment issues and print fixes |
| `task dev` | Build, install to `~/bin/arc`, restart the daemon service, and run host setup |
| `task host-setup` | One-time privileged host setup; prompts for sudo only if something is missing |
| `task host-setup-check` | Report outstanding host setup without changing anything |
| `task build-arcanum` | Lint, test and build through Golem's local pnpm and Go builders, then produce the binary with the embedded dist |
| `task install-arcanum` | Install binary + generate completion |
| `task reset-frontend` | Wipe and reinstall frontend `node_modules` (fixes post-upgrade pnpm hangs) |
| `task clean-projects` | Remove all build artifacts |

## Troubleshooting

The toolchain is mise-managed to keep builds reproducible across machines and
CI. Most environment problems come from a *previous* Node/npm setup conflicting
with mise. Run **`task doctor`** first — it detects each issue below
(read-only) and prints the exact fix. `task setup` also runs these checks
quietly and nudges you to `task doctor` if it finds something.

### `pnpm install` hangs forever (no output, CPU idle)

After a **pnpm or Node major upgrade**, a `node_modules` tree created by the old
pnpm can deadlock the new pnpm's worker threads, so `pnpm install` hangs with no
output. This only affects existing checkouts (a fresh clone is fine). Fix:

```bash
task reset-frontend          # wipes workspace node_modules and reinstalls
```

### `pnpm` / `node` "command not found" in a script or CI

Non-interactive shells don't run mise's shell activation, so the shims aren't on
`PATH`. Prefix build and local development commands with `mise exec --` or
activate mise first:

```bash
eval "$(mise activate bash)"
```

### A system / nvm Node shadows mise's Node

If you previously installed Node via `apt` or [nvm](https://github.com/nvm-sh/nvm),
that binary can take precedence over mise's in non-activated shells (and nvm's
shell banner can even pollute command output captured by tests). `task doctor`
flags this. To converge on mise:

```bash
sudo apt-get remove -y nodejs npm           # remove apt-managed Node
# remove the NVM_DIR lines from ~/.bashrc (or ~/.zshrc), then:
rm -rf ~/.nvm ~/.config/nvm                  # remove nvm
```

### `~/.npmrc` has a `prefix` / `globalconfig` setting

A global npm `prefix`/`globalconfig` is incompatible with nvm and steers pnpm's
global bin to the wrong place. mise manages tool locations, so these are
obsolete — remove those lines from `$HOME/.npmrc`.

### "Config files … are not trusted" from mise

mise refuses to read an untrusted `mise.toml`. Run `task setup` (or
`mise trust` in the repo root) once to trust it.

### pnpm settings appear to be ignored

pnpm ≥ 10 no longer reads `overrides` / `onlyBuiltDependencies` from the `pnpm`
field in `package.json`. They now live in
[`projects/arcanum/pnpm-workspace.yaml`](https://github.com/duplicateguid/repo-warden/blob/main/projects/arcanum/pnpm-workspace.yaml).
Edit them there.

## Adding a skin

A skin is the overall look of the dashboard; the colour theme is separate and any skin must work with every theme. [ADR 017](../adrs/017-app-skins/) records why it is built this way. Paths below are relative to `projects/arcanum`.

### 1. Register it

In `src/app/skins/registry.ts`, add the id to the `SkinId` type and add a `SkinDefinition` to `SKINS`. Every field is required:

| Field | What it sets |
|-------|--------------|
| `id` | The stored value. It must match the key in `SKINS`. |
| `label` | The name shown in **Settings → Appearance → Style**. |
| `description` | One sentence shown under the label. |
| `cardStyle` | Which repository card the skin pairs with: `ledger` or `tarot`. It also picks the sample drawn in Settings, and `tarot` shows the card label settings. |
| `repoGrid` | A function from the workspace width to the classes of the repository grid (see `repoGrid.ts`). |
| `paperGround` | Whether the stylesheet puts panels on paper. It turns on the paper checks in the contrast suite, and the card primitives draw paper faces. |
| `ownPullRequestList` | Whether the skin has its own `pullRequestList` presenter. Settings then hides **List Layout** (`pr_layout`) and **Expanded view** (`pr_expanded_view`). |
| `glyphSet` | Background glyphs drawn while that setting is `auto`: `classic` or `arcane`. |
| `defaultTheme` | The theme the skin ships with. It is used only while this skin is the default and no theme is stored. |
| `slots` | The presenters the skin replaces. `{}` keeps Ledger's layouts. |

The server needs no change: it stores any id that is a lower-case letter followed by up to 31 lower-case letters, digits or hyphens, so keep the new id to that shape. It treats any other id as unset. Update the `skin` values in the [configuration](../configuration/) and [API](../api-reference/) references.

### 2. Write the stylesheet

Create `src/styles/skins/<id>.css` and import it in `src/styles/index.css`. Scope rules to `[data-skin='<id>']`, which the app sets on the root element, and put them in `@layer components` so that a view's utility classes can still adjust one instance.

Style the classes the primitives render. The stylesheet test requires at least `.arc-surface`, `.arc-surface-header`, `.arc-table-head-cell` and `.arc-table-cell`, and a red rim for `[data-tone='danger']` cards and slips. `ledger.css` is the shortest complete example. The Stats day chart also carries `.arc-chart-window` and `.arc-chart-bar`, which are optional: `tarot-chart.css` uses them to draw the bars in a dark window.

A paper skin (`paperGround: true`) has more to do. The contrast suite reads the paper, light-theme, frozen-card and sick-card rules from the skin's own stylesheet. The `.arc-paper` rules in `tarot.css` apply only under `[data-skin='tarot']`, so a second paper skin writes its own under its own id. In a dark theme Tarot draws panels, slips and rail strips on night paper (the same grain on a dark ground, in the theme's light text) through one `html.dark :is(…)` rule; the contrast suite applies that rule to the panel cases when the stylesheet has it. The app shell wraps every tab's content in `OpenSurfaces`: on a paper skin each `Surface` inside is then drawn open as `.arc-block`, with no ground or frame and a rule between neighbours, while Ledger still draws it as a panel. A `Surface` outside the shell (a dialog) is still a framed night-paper panel. A list of slips with the class `arc-open-list` (the cantrips) is drawn the same way: one per row, a rule under each, no box.

### 3. Add presenters, only where the layout differs

Put them in `src/app/skins/<id>/` and list them in the skin's `slots` as lazy imports. A presenter takes the slot's props from `src/app/skins/slots.ts`, receives data and callbacks, and fetches nothing. The repository cards are the exception: their pull request badge loads its own data. View state of its own, such as a grouping choice, stays in the presenter.

| Slot | Replaces |
|------|----------|
| `repoCard` | One repository on the Repositories grid |
| `deckSummary` | The summary after the last card (empty in Ledger) |
| `pullRequestList` | The Pull Requests page below the header |
| `clusterOverview` | The Overview pane of Clusters |
| `codexCatalog` | The listing of one Codex section |
| `golemStats` | The golem summary of one repository |
| `achievementList` | The trophy case of achievements, on the Achievements destination and a repository's Achievements tab |
| `dock` | The navigation in the panel header |
| `secondaryRail` | The sub-section rail |

Do not test which skin is active in a view. If a view needs to differ, add a primitive, a slot or a definition field.

### Adding a slot

1. Add a line with its props type to `SlotProps` in `src/app/skins/slots.ts`.
2. Register the Ledger presenter in `registry.ts`. The compiler requires it, because Ledger is the fallback.
3. Render `<SkinSlot name="..." />` from the view in place of the old markup. The names `name` and `fallback` are reserved and cannot be slot props.
4. Add fixture props to `FIXTURES` and the expected text to `EXPECTED` in `registry.test.tsx`. If a skin leaves the slot visibly empty on purpose, list it in `EMPTY_SLOTS`.

### Guard tests

`task build-arcanum` runs these with the rest of the suite. All are in `src/app/skins/`.

| Test | Checks |
|------|--------|
| `registry.test.tsx` | Each skin has a real default theme and every slot renders from its fixture |
| `SkinSlot.test.tsx` | A skin with no slots falls back to Ledger |
| `skins.contrast.test.ts` | Inks, accents, edges and controls on paper meet the contrast floors in every theme |
| `stylesheets.test.ts` | Each stylesheet is imported, styles the primitives, and declares paper exactly when `paperGround` says so |
| `skinIdComparison.guard.test.ts` | No source outside `skins/` compares the skin id |

## Code Conventions

### Go

- **No external git library** — We shell out to the `git` binary via `os/exec` for reliability and to match what the user has installed.
- **Cobra** for CLI commands — Each command is a separate file in `cmd/`.
- **Chi** for HTTP routing — Lightweight, stdlib-compatible.
- **Lipgloss** for terminal styling — Tokyo Night color palette defined in `internal/ui/theme.go`.
- Keep packages small and focused. Each `internal/` package has a single responsibility.

### Frontend

- **React 19** with TypeScript
- **Tailwind CSS 4** for styling (Tokyo Night color palette via CSS variables)
- **@loom/ui** — shared component library (Radix primitives), imported as `@loom/ui/button`
- **@loom/utils** — shared utilities (`cn()` helper)
- **Sonner** for toast notifications
- API client in `src/app/api/client.ts` — all fetch calls go through typed functions
- UI components live in `packages/ui/src/` and are consumed via pnpm workspace protocol

### Tests

- **Table-driven / parameterised tests** for anything validating multiple inputs, rather than duplicated test bodies.
- **Make a new guard fail before you trust it.** Change the thing it protects, watch the named test go red, then revert. A guard that has never been observed failing has not been shown to guard anything, and this is much cheaper to do when you write it than to discover later.

  When doing this, copy the file aside and `diff` it after applying the change, to prove the edit actually landed. An edit that silently matches nothing is indistinguishable from a genuine coverage gap, and it will send you off writing a test for a hole that does not exist. Don't revert with `git checkout <file>` — on a tracked file that discards your *implementation* rather than the experiment, and on an untracked file it does nothing at all.

- **Assert on totals, not on the presence of a token.** `expect(cls).toContain('px-2')` still passes after someone appends `px-4`, which is exactly the edit that breaks a width budget. Parse the values and assert the sum.
- **Read every channel a value can arrive through.** A guard that inspects `className` will not see an equivalent cost written as an inline style. Sum the channels rather than preferring one — what matters is the total, not the syntax that expressed it.
- **jsdom computes no layout.** Every width in it is `0`, so a test comparing two measured values can pass by comparing nothing. Where a real box model is the point, stub `getBoundingClientRect` with concrete numbers, or measure in a browser.
- **Delete coverage whose subject is gone.** A test whose subject no longer exists cannot fail, and reads as protection while providing none. When removing a module, check each referencing test for whether it tests the dead thing or merely *through* it — the second kind is live coverage that happens to sit next to dead coverage, and deleting it wholesale loses real guards.

  Grepping for importers only finds coupling **by name**. Tests can be coupled to a subject **by value** — contrast suites that import only colour tokens, snapshots, fixtures keyed on string ids, anything asserting against a DOM query — and those have no edge in the import graph at all, so a careful reading of it will not surface them. For a token-only test the question is "what element renders this pair, and does it still exist?", which is a search of the render tree instead.

  That list is the set we have hit, not the set that exists; add to it when you find a sixth. It was assembled by applying the rule above twice from different vantage points, and the second application found a gap the first could not see — nothing in the rule's own logic surfaces its limits, so treat the categories as evidence rather than as a specification.

  When such a test is orphaned, delete it rather than repointing it at some other element that happens to use the same values. A green test guarding a pair nobody chose to guard is the assertion's subject invented to justify its survival.

### Commits

Follow [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: add repo grouping support
fix: handle repos with detached HEAD
docs: update CLI reference for pull command
refactor: extract status badge into shared component
```

## Submitting Changes

1. Create a feature branch from `main`
2. Make focused, atomic commits
3. Ensure `task build-arcanum` succeeds
4. Open a pull request with a clear description
5. Address review feedback

## Reporting Issues

When filing a bug, please include:

- Output of `arc --version`
- Operating system and Go version (`go version`)
- Steps to reproduce
- Expected vs. actual behavior
- Relevant terminal output or screenshots
