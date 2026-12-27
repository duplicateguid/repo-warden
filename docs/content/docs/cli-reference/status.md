+++
title = "arc status"
description = "Show the status of all tracked repositories."
icon = "checklist"
draft = false
toc = true
weight = 220
tags = ["cli", "repositories", "git"]
+++

## `arc status`

Shows every tracked repository in one table. It does not fetch, so **Behind** reflects the last fetch; run [`arc refresh`](../refresh/) first for current numbers.

```console
$ arc status
  Arcanum — Git Repository Manager

  5 repositories  ✓ 2 clean  ·  ● 1 uncommitted  ·  ↑ 1 ahead  ·  ↓ 1 behind

╭─────────────────┬────────────────────┬─────────────────┬───┬───┬───╮
│ NAME            │ BRANCH             │ STATUS          │ ↑ │ ↓ │ Δ │
├─────────────────┼────────────────────┼─────────────────┼───┼───┼───┤
│ atlas-api       │ feature/rate-limit │  ✓ Clean        │ · │ · │ · │
│ billing-service │ main               │  ● Uncommitted  │ · │ · │ 2 │
│ docs-site       │ main               │  ↓ Behind       │ · │ 1 │ · │
│ mobile-app      │ main               │  ↑ Ahead        │ 1 │ · │ · │
│ web-client      │ feature/login      │  ✓ Clean        │ · │ · │ · │
╰─────────────────┴────────────────────┴─────────────────┴───┴───┴───╯
```

`↑` and `↓` count commits ahead of and behind the upstream branch; `Δ` counts changed files. A repository that cannot be read shows `error`. With nothing tracked, the command suggests running [`arc scan`](../scan/).

## Statuses

| Status | Meaning |
|--------|---------|
| `✓ Clean` | Nothing to commit, push or pull |
| `● Uncommitted` | Modified, added, deleted or untracked files |
| `↑ Ahead` | Commits not yet pushed |
| `↓ Behind` | Upstream commits not yet pulled |
| `⇅ Diverged` | Both ahead and behind |
| `✗ Conflict` | Unmerged paths |

When more than one applies, the first of Conflict, Uncommitted, Diverged, Ahead, Behind wins.
