---
date: '2026-12-24'
title: 'Single Binary with an Embedded Dashboard'
draft: false
icon: "inventory_2"
description: 'Compile the React dashboard into the arc Go binary with go:embed, so one file is the CLI, the daemon and the web UI.'
weight: 1
tags: ["architecture", "deployment"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

Arcanum is a CLI and a web dashboard for one developer's workstation. The dashboard is a React app that needs a server to host it and an API to talk to. How should the two be packaged so that installing and updating stay a single step?

## Considered Options

1. **One Go binary with the built dashboard embedded** through `//go:embed`
2. **Two processes**, a Go API server and a separate Node or static file server
3. **A desktop shell** such as Electron
4. **A terminal UI only**, with no web dashboard

## Decision Outcome

Chosen option: **one Go binary with the built dashboard embedded**, because installing or updating Arcanum is then a matter of replacing one file, and the API and the UI that calls it always come from the same build.

- Vite writes its output to `projects/arcanum/internal/server/dist`.
- `internal/server/embed.go` embeds that directory with `//go:embed all:dist`.
- The server returns `index.html` for any path that is not an embedded file, so client-side routes survive a reload.
- The build writes a brotli and a gzip copy next to each script and stylesheet of a kilobyte or more, and the server sends the one the browser accepts, so nothing is compressed while serving.
- Files with a content hash in their name are sent as `immutable`. `index.html` carries the auth token and is sent as `no-store`.
- During development, the Vite dev server proxies `/api` to a running daemon, so UI work does not need a Go rebuild.

## Consequences

### Positive

- No Node.js or web server is needed at run time.
- The self-updater has one file to download and swap.
- API and dashboard versions cannot drift apart.

### Negative

- The frontend must be built before the Go binary, so the two builds run in order. See [ADR 003](/docs/adrs/003-golem-build-with-mise-toolchain/).
- A UI-only change still means shipping a new binary.
- Fonts, images, scripts and their compressed copies all count towards the binary's size.
