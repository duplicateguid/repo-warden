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

The build first vets the Go code for macOS (see [Fast Checks](#fast-checks)), then has these stages:

1. **`gol build pnpm arcanum --local`** — installs the locked frontend dependencies, type-checks, compiles React to `internal/server/dist/`, writes a brotli and a gzip copy of each script and stylesheet of a kilobyte or more beside it, and runs the vitest suite with coverage
2. **`gol build go arcanum --local`** — tests the backend and compiles a single binary with `//go:embed all:dist`
3. **`task install-arcanum`** — copies binary to `~/bin/arc`, generates bash completion

`task build-arcanum` runs the first two stages only. `task dev` stops the user
service, runs all three, reinstalls or restarts the service, and runs
`task host-setup`. Both builders use the mise-pinned host toolchain by default.

The frontend is embedded in the Go binary via `//go:embed all:dist`, so the first two stages run in that order. `task build-arcanum` clears `artifacts/projects/arcanum/` first and leaves the binaries and their `SHA256SUMS` there, with the frontend coverage report in `test-results/lcov.info`. Only `arc`, for Linux, is built, except in CI on `main`: a push or a manual run there also builds `arc-darwin-arm64` and `arc-darwin-amd64`. To use containerized builders instead of the host toolchain, run `task build-arcanum LOCAL_BUILD_ARG=`. The macOS vet still runs with the host Go that `task setup` provisioned, even in containerized mode.

## Fast Checks

While you work, check only what you changed. These tasks build no bundle and no binary, and never touch the service, its files in `~/.config/arcanum`, `~/bin` or system setup, so they are safe to run while Arcanum is in use:

```bash
task check-go PKG=./internal/git/...   # vet and test one Go package
task check-ui FILES=src/app/hooks      # typecheck, then run vitest on one path
task check                             # both, on the whole tree
```

`PKG` and `FILES` are relative to `projects/arcanum`. To pass several values, quote them: `PKG="./internal/git/... ./internal/tls/..."`. An empty value or a path that does not exist is an error; a `FILES` path that exists but holds no tests is skipped as long as another one has some. Each task stops at the first failure, exits non-zero, and ends by printing its wall time.

They work in a fresh checkout once `task setup` has provisioned the toolchain. The frontend checks install the locked dependencies into `node_modules` if they are missing. If no UI bundle is built, the Go checks compile against a temporary placeholder and leave `internal/server/dist` as it is.

Every fast check, `task check-ui` included, also runs the Go test that fails when the [generated API types](../conventions/#frontend) are out of date.

`task check-go` and `task check` also vet the same packages with `GOOS=darwin`, test files left out, because the tests run on Linux only and would not notice code that does not compile for macOS. `task build-arcanum` does this for the whole tree, so a pull request that breaks the macOS build fails in CI even though it builds no macOS binary.

The Go tests run with a temporary home directory, which is removed afterwards, because some of them write Arcanum's configuration. The test packages set one up themselves too (see [Conventions](../conventions/#tests)), so `task build-arcanum` and a plain `go test` also leave your real `~/.config/arcanum` alone. Outside the checkout, the fast checks write only the tools' own caches and state, such as the Go build cache and the pnpm store.

Like every task in this repository, they first run `gol repo-version`, and Golem may update itself when it starts.

The fast checks do not replace `task build-arcanum`, which also builds the bundle and the binary: run it before you open a pull request.

## Measuring Performance

These measurements are for comparing a change with what was there before. Take both
sides on the same machine, note its load (`uptime`), and run one measurement at a time.

| What | Command |
|------|---------|
| Time and allocations of one status read and one worktree listing | `go test ./internal/git/ -run '^$' -bench 'GetRepoInfo|ListWorktrees' -benchmem -count=5` (in `projects/arcanum`) |
| `git` and `gh` processes per request | `go test ./internal/server/ -run TestProcessCounts -v` (in `projects/arcanum`) |
| Start-up asset sizes, asset response headers and endpoint times | `task build-arcanum`, then `scripts/perf-baseline.sh <scratch-dir>` |
| Go test time per package, all packages at once | `GOFLAGS=-count=1 task check-go PKG=./...` |
| Go test time per package, one at a time | `GOFLAGS='-count=1 -p=1' task check-go PKG=./...` |
| vitest time (its `Duration` line) | `task check-ui FILES=src` |

`scripts/perf-baseline.sh` serves the [demo data](https://github.com/duplicateguid/repo-warden/blob/main/docs/scripts/demo-data.sh) in its sandbox on a free port, so it needs
what that script needs (Linux, `bwrap`, `git`, `/usr/bin/python3`) and leaves your
running service alone. `gh` is a stub there, so the times include no request to GitHub.

`TestProcessCounts` is part of the ordinary tests: it fails when one of these requests
starts more processes than the limit written beside it.

## Task Commands

| Command | Description |
|---------|-------------|
| `task setup` | Provision the pinned toolchain (go, node, pnpm, jq) via mise — run once after cloning |
| `task doctor` | Diagnose toolchain/environment issues and print fixes |
| `task dev` | Build, install to `~/bin/arc`, restart the daemon service, and run host setup |
| `task host-setup` | One-time privileged host setup; prompts for sudo only if something is missing |
| `task host-setup-check` | Report outstanding host setup without changing anything |
| `task check-go PKG=<package>` | Vet Go packages for Linux and macOS and test them, without a UI bundle |
| `task check-ui FILES=<path>` | Typecheck the frontend and run vitest on a path |
| `task check` | Run both checks on the whole tree, without building the bundle or the binary |
| `task generate-types` | Generate the dashboard's API types from the Go types |
| `task build-arcanum` | Lint, test and build through Golem's local pnpm and Go builders, then produce the binary with the embedded dist |
| `task install-arcanum` | Install binary + generate completion |
| `task reset-frontend` | Wipe and reinstall frontend `node_modules` (fixes post-upgrade pnpm hangs) |
| `task clean-projects` | Remove all build artifacts |
