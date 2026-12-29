---
date: '2026-12-24'
title: 'Build Through Golem with a mise-Pinned Toolchain'
draft: false
icon: "construction"
description: 'Build the dashboard and the Go binary with two ordered golem commands that run on the host toolchain pinned in mise.toml.'
weight: 3
tags: ["build", "golem", "mise", "ci"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

A build needs Go, Node and pnpm, runs two test suites, and has to finish the dashboard before the Go compiler embeds it ([ADR 001](/docs/adrs/001-single-binary-embedded-dashboard/)). How should this be driven so that a laptop and CI do the same thing with the same tool versions?

## Considered Options

1. **Golem builders on a host toolchain pinned by mise**
2. **Golem builders in containers** by default
3. **Hand-written tasks** calling `pnpm` and `go` directly, with each contributor installing the tools

## Decision Outcome

Chosen option: **golem builders on a host toolchain pinned by mise**, because golem supplies the same install, build and test steps for each language, and mise supplies the same tool versions everywhere without container images to pull.

`task build-arcanum` in `taskfile.yml` runs, in this order:

1. `scripts/check.sh darwin`, which vets the Go code for macOS.
2. `gol build pnpm arcanum`, which writes the dashboard to `internal/server/dist`.
3. `gol build go arcanum --binary-name arc`, which embeds it.
4. Steps that stage the frontend coverage report and write `SHA256SUMS`. They are last because the Go build recreates the artifacts directory.

Both builders receive `--local` by default. Setting `LOCAL_BUILD_ARG=` to an empty value selects golem's containerized builders. `mise.toml` pins Go, Node, pnpm and jq, and the CI workflow turns on mise for the same reason.

## Consequences

### Positive

- `task dev` and CI go through the same build task.
- mise is the only tool manager a contributor has to install for the language toolchain.
- A version bump of Go, Node or pnpm is a one-line change.

### Negative

- Contributors need `gol`, `task` and mise before the first build.
- The two builds cannot run in parallel.
- A host build is less isolated than a container: stray Node managers or stale `node_modules` can interfere. `task doctor` exists to report them.
- The Go version is stated in both `mise.toml` and `go.mod`, and the two must be kept aligned by hand.
