---
date: '2026-12-24'
title: 'One Version Source in version.yaml'
draft: false
icon: "sell"
description: 'Keep the product version in version.yaml at the repository root and resolve it with gol repo-version.'
weight: 4
tags: ["versioning", "release", "golem"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

The build, the release and the binary all need to agree on one version number. The repository holds both a Go module and a pnpm package, and each ecosystem has its own habit for storing versions. Where does the number live?

## Considered Options

1. **A `version.yaml` file** at the repository root, read through `gol repo-version`
2. **Git tags**, with the version derived from the latest tag
3. **`package.json`**, with the Go build reading it from there

## Decision Outcome

Chosen option: **`version.yaml`**, because it belongs to neither language, it can be reviewed in the pull request that changes it, and golem already understands it.

- The file has three fields: `major`, `minor` and `patch`.
- `taskfile.yml` sets `SEMVER` from `gol repo-version`.
- CI on `main` publishes a release of the version in the file.
- Release builds inject the version into the `Version` variable in `cmd/root.go`. Its value without injection is `dev`.

## Consequences

### Positive

- The version is a reviewed change, visible in the diff.
- Nobody has to create a tag by hand to release.
- The dashboard can show versions of other golem repositories by reading the same file. It runs `gol repo-version` only if the file cannot be parsed.

### Negative

- Every branch that ships a change has to remember the bump, and parallel branches can conflict on it.
- Resolving the version in the build requires `gol`.
