+++
title = "Architecture overview"
description = "The binary, its packages and the path of a request."
icon = "schema"
draft = false
toc = true
weight = 0
aliases = ["/docs/architecture/", "/docs/architecture/overview/"]
tags = ["architecture", "daemon", "dashboard", "plugins"]
+++

## The binary

Arcanum is one Go binary, `arc`, with no external database. It holds:

- the **CLI**, which works on your tracked repositories directly, without a running server;
- the **server**, a REST and WebSocket API started by `arc daemon foreground`, or by the systemd user service that `arc daemon install` sets up;
- the **dashboard**, a React app compiled to static files and embedded in the binary.

Git work is done by running your installed `git`, so results match what you see in a terminal. State is kept in files: configuration and data under `~/.config/arcanum/`, logs under `~/.local/state/arcanum/logs/`.

## Packages

All paths are under `projects/arcanum/`.

| Package | Responsibility |
|---------|----------------|
| `cmd/` | CLI commands (Cobra) |
| `internal/server/` | HTTP and WebSocket handlers, security headers, the embedded dashboard |
| `internal/auth/` | Per-start token, `Host` and `Origin` checks |
| `internal/tls/` | Local certificate authority, certificates and trust |
| `internal/config/` | `config.yaml` load and save |
| `internal/daemon/`, `internal/health/`, `internal/hostsetup/` | systemd user service, health probe, checks for the bare `arcanum` URL |
| `internal/git/`, `internal/github/` | Git operations and worktrees; pull requests through `gh` |
| `internal/scanner/`, `internal/refresh/`, `internal/scheduler/` | Repository discovery, fetch and fast-forward, periodic sync |
| `internal/platform/` | What works on each operating system |
| `internal/repolock/` | One change at a time to a repository |
| `internal/rebaseassist/` | The agent of an assisted rebase |
| `internal/background/` | Background work that is stopped and waited for together |
| `internal/jobs/` | Background jobs, which run outside the daemon; `pueue/` is the queue they run in |
| `internal/notification/` | Event bus, digest, stored history and live push |
| `internal/terminal/`, `internal/session/`, `internal/shellenv/` | Browser terminal (PTY), saved command output, shell environment |
| `internal/plugin/`, `internal/codex/`, `internal/cantrip/` | Runes and aspects, the plugin registry, cantrips |
| `internal/familiar/`, `internal/agentcli/`, `internal/copilotmodels/` | Agent sessions and worktree states, AI CLI command lines and models |
| `internal/security/` | Vulnerability scans and fixes |
| `internal/instructions/` | Instruction files that Claude Code and Copilot read; findings about them; setup installs. `proposal/` stores proposed changes and writes the approved ones; `pass/` has an agent without tools propose one |
| `internal/cluster/`, `internal/golemstats/`, `internal/docserver/` | Cluster view, golem run history, a repository's docs server |
| `internal/repolabel/`, `internal/usage/` | Card labels, local usage records |
| `internal/updater/`, `internal/ui/`, `internal/parallel/`, `internal/boundedexec/`, `internal/safepath/`, `internal/atomicfile/` | Self-update, CLI styling, bounded concurrency, subprocesses that cannot hang, path safety, crash-safe file writes |
| `src/` | React dashboard: views, shell, skins and themes |
| `packages/` | Shared frontend packages `@loom/ui` and `@loom/utils` |

## A dashboard request

The browser loads the embedded page from the server, which puts a token, generated at each start, into it. Every request must pass a `Host` check, and calls to `/api` (except `/api/health` and `/api/version`) and `/ws/*` must carry the token. The router hands the call to a handler in `internal/server`, which reads the configuration and calls the package that does the work, usually `internal/git`, and returns JSON. Changes made in the background, such as a scheduled sync, are published on the notification bus and pushed over `/ws/notifications`, so open views refetch. Events sent while that socket is down are lost, so when it reconnects every open view that updates live, and the notification list, refetches once. The terminal is a separate WebSocket, `/ws/terminal`, bridged to a login shell in the repository. That of an agent session is bridged to the background job that holds it.

The CLI takes the shorter path: `arc status` loads the configuration, calls `internal/git` for each repository and prints a table.

## Frontend

The dashboard is React and TypeScript, styled with Tailwind CSS and built with Vite. A **theme** sets the colours and a **skin** sets the layout; views render slots that a skin fills. See [Adding a skin](../../contributing/adding-a-skin/).

## Decisions

| ADR | Decision |
|-----|----------|
| [001](../../adrs/001-single-binary-embedded-dashboard/) | Single binary with an embedded dashboard |
| [002](../../adrs/002-git-cli-over-git-library/) | Git CLI rather than a Git library |
| [005](../../adrs/005-loopback-binding-token-and-ssh-tunnel/) | Loopback binding and token |
| [006](../../adrs/006-local-https-with-trusted-ca/) | Local HTTPS with a trusted CA |
| [007](../../adrs/007-pty-terminal-and-command-allowlist/) | PTY terminal and command allowlist |
| [008](../../adrs/008-separate-plugin-tiers/) | Separate plugin tiers |
| [011](../../adrs/011-per-category-notifications-with-digest/) | Per-category notifications with a digest |
| [017](../../adrs/017-app-skins/) | App skins |
| [019](../../adrs/019-bounded-subprocesses/) | Bounded subprocesses |
| [021](../../adrs/021-one-lock-per-repository/) | One lock per repository |
| [022](../../adrs/022-drain-before-stopping/) | Drain before stopping |
| [023](../../adrs/023-platform-support/) | Linux first, macOS with stated gaps, Windows through WSL |
| [024](../../adrs/024-api-types-generated-from-go/) | API types generated from Go |
| [025](../../adrs/025-contrast-floors-for-every-theme/) | Contrast floors for every theme |
| [026](../../adrs/026-sync-stops-at-uncommitted-changes/) | A sync stops at uncommitted changes |
| [027](../../adrs/027-background-scans-yield/) | Background scans yield and run at low priority |
| [028](../../adrs/028-assisted-rebase/) | An opt-in agent resolves a stopped rebase |
| [029](../../adrs/029-instruction-files-findings-and-writes/) | Rules find problems in instruction files; nothing is written without approval |
| [030](../../adrs/030-bounded-instructions-report/) | The instructions report gives each repository a budget of work and time, and is returned partial when time runs out |
| [031](../../adrs/031-per-scope-view-of-instruction-files/) | Each repository, and the user, has its own view of the instruction files it reaches; the report says of a file what its owner's view is |
| [032](../../adrs/032-writing-approved-instruction-files/) | Which instruction files an approved proposal may write, and how proposals and the replaced texts are stored |
| [033](../../adrs/033-setup-installs-from-the-daemon/) | Arcanum installs three parts of the setup itself: a request names only the row, and what runs is what was previewed |
| [034](../../adrs/034-background-passes-without-tools/) | An agent that works on an instruction file in the background has no tools and can only answer with a proposal |
| [035](../../adrs/035-background-jobs-on-pueue/) | Background jobs run outside the daemon, on Arcanum's own pueue |
| [036](../../adrs/036-agent-sessions-hosted-in-jobs/) | An agent session runs in a job, which holds its terminal, and outlives the page and the daemon |

The [full list](../../adrs/) has the rest.
