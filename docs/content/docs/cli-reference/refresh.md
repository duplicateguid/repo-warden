+++
title = "arc refresh"
description = "Fetch all remotes and fast-forward eligible branches."
icon = "refresh"
draft = false
toc = true
weight = 260
tags = ["cli", "git", "sync"]
+++

## `arc refresh [repo-name] [--dry-run]`

A normal run fetches all remotes (with `--prune`) and fast-forwards every local branch that is behind its upstream, including branches that are not checked out. Without a `repo-name` it covers every tracked repository.

With `--dry-run` it does not fetch or move any branch. It reports which branches would be fast-forwarded (`would fast-forward (N behind)`), judging from the tracking refs as of the last fetch, so commits pushed since then are not shown.

```console
$ arc refresh
  Arcanum — Git Repository Manager

  ⟳ atlas-api
    · feature/rate-limit   already up to date
    ✓ main                 fast-forwarded (1 behind)

  ⟳ billing-service
    · main                 already up to date

  ⟳ docs-site
    ✓ main                 fast-forwarded (1 behind)
```

| Mark | Meaning |
|------|---------|
| `✓` | Fast-forwarded (in a dry run, would be) |
| `·` | Already up to date (a branch that is only ahead counts as this) |
| `⚠` | Diverged: left alone |
| `-` | No upstream branch: left alone |
| `✗` | The update, or the fetch, failed |

| Argument / Flag | Description |
|-----------------|-------------|
| `repo-name` | Refresh only this repository |
| `--dry-run` | Report from the last fetch without fetching or changing anything |

The dashboard server's scheduled job does more than this: it runs [`arc sync`](../sync/) on every tracked repository, which can stash, rebase, push with `--force-with-lease` and delete merged branches.
