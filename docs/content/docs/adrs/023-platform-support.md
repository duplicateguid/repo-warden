---
date: '2026-12-29'
title: 'Linux First, macOS With Stated Gaps, Windows Through WSL'
draft: false
icon: "devices"
description: 'Publish macOS binaries with their gaps stated, send Windows users to WSL, and have the server report what its platform can do.'
weight: 23
tags: ["architecture", "platform", "release"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-29 |

## Context and Problem Statement

Releases held one Linux binary. The service, the restart after an update, the URL without a port and the Zellij clean-up rest on systemd or `/proc`. The code cross-compiles for macOS, but there is no Mac to develop on. Which platforms should be published, and how should a user learn what does not work on theirs?

## Considered Options

1. **Linux only**
2. **Linux and macOS, with the gaps stated**, and Windows through WSL
3. **Full macOS support**, with a launchd service and replacements for the rest
4. **A native Windows binary** as well

## Decision Outcome

Chosen option: **Linux first, macOS published with stated gaps, Windows through WSL**. Most of Arcanum is expected to work on macOS as it is. Full support is code that nobody can run before releasing it. A native Windows build would have no terminal, no service and no Zellij, and could not rename a new binary over the running one.

- Linux/amd64 is the platform that is developed and tested. macOS binaries (`arm64`, `amd64`) are built and published from `main` only. Pull requests only vet the Go code for macOS.
- On a platform where something cannot work, it is absent or says so. CLI commands that cannot work are not registered, a run-time check made while the command tree is built, so that a test on Linux covers both trees. Build tags would leave the macOS tree uncompiled and untested.
- `internal/platform` is the one place that says what a platform supports. The server reports it in `GET /api/version`, and the dashboard disables controls from that answer. It does not guess from the browser, which need not run on the server's machine.
- The documentation lists every known gap, in [Platform support](../../getting-started/platform-support/).

## Consequences

### Positive

- macOS users are expected to be able to install a release and update it with `arc update`.
- A control that cannot work says why, instead of failing with an error from `systemctl`.
- Adding support for something is a change to one capability and its implementation.

### Negative

- The macOS binaries are not notarized, and are started on a Mac only after they have been released, by one CI job.
- macOS users have no service and no automatic updates.
- Capability checks have to be kept up as platform-dependent features are added.
