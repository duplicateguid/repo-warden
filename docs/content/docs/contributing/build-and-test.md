+++
title = "Build and Test"
description = "The build stages and task commands."
icon = "science"
draft = false
toc = true
weight = 520
tags = ["contributing", "build", "golem"]
+++

## Stages

`task build-arcanum` is the validation task: it must pass before you open a pull request. CI runs the same build.

The build has these stages:

1. **`gol build pnpm arcanum --local`** — installs the locked frontend dependencies, type-checks, compiles React to `internal/server/dist/`, and runs the vitest suite with coverage
2. **`gol build go arcanum --local`** — tests the backend and compiles a single binary with `//go:embed all:dist`
3. **`task install-arcanum`** — copies binary to `~/bin/arc`, generates bash completion

`task build-arcanum` runs the first two stages only. `task dev` stops the user
service, runs all three, reinstalls or restarts the service, and runs
`task host-setup`. Both builders use the mise-pinned host toolchain by default.

The frontend is embedded in the Go binary via `//go:embed all:dist`, so the first two stages run in that order. `task build-arcanum` clears `artifacts/projects/arcanum/` first and leaves the binary and its `SHA256SUMS` there, with the frontend coverage report in `test-results/lcov.info`. To use containerized builders instead of the host toolchain, run `task build-arcanum LOCAL_BUILD_ARG=`.

## Task Commands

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
