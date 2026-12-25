---
date: '2026-12-24'
title: 'Runes, Cantrips and Aspects as Separate Plugin Kinds'
draft: false
icon: "extension"
description: 'Use three plugin kinds with their own shape and life cycle, and one codex that catalogues them.'
weight: 8
tags: ["plugins", "architecture", "codex"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

People extend Arcanum in different ways: a one-line shell command on a repository, a whole CLI tool under `arc`, or an optional part of the dashboard. Should one plugin format cover all of these?

## Considered Options

1. **Three kinds, each with its own definition**, listed in a shared catalogue
2. **One manifest format** with optional sections for every capability
3. **In-process Go plugins**

## Decision Outcome

Chosen option: **three kinds, each with its own definition**, because the smallest extension should cost one YAML entry, and should not have to carry the packaging that a full CLI tool needs.

| Kind | What it is | Where it is defined |
|------|------------|---------------------|
| **Cantrip** | A shell command run on one repository or all of them | The `cantrips` map in `config.yaml`, on top of a built-in set |
| **Rune** | An executable registered as an `arc` subcommand | `rune.yaml` in its own directory |
| **Aspect** | A named, switchable part of the dashboard | `aspect.yaml` in its own directory |

The **codex** is not a fourth kind. It is the index of what is available, embedded in the binary, with `codex.source` able to point the CLI at another one.

Runes run as separate processes, and invalid plugin directories are skipped during discovery. A user's cantrip replaces a built-in cantrip of the same name.

## Consequences

### Positive

- Adding a cantrip needs no packaging, build or install step.
- A rune can be written in any language, and an existing CLI can be wrapped without changes.
- Optional features can ship switched off. The Clusters view appears only while the `clusters` aspect is enabled.

### Negative

- There are three sets of names, commands and screens to learn and maintain.
- An extension that needs both a command and a dashboard part has to ship as two plugins.
- The dashboard views behind aspects are compiled in. The server can serve an aspect's bundle, but the dashboard does not load it.
