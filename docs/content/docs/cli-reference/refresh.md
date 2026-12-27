+++
title = "arc refresh"
description = "Fetch all remotes and fast-forward eligible branches."
icon = "refresh"
draft = false
toc = true
weight = 260
+++

## `arc refresh [repo-name] [--dry-run]`

Fetches all remotes (with `--prune`) and fast-forwards every local branch that is behind its upstream, including branches that are not checked out. Without a `repo-name` it covers every tracked repository.

> **Warning:** `--dry-run` does not currently prevent changes. It prints a dry-run notice, then fetches and fast-forwards exactly as a normal refresh does.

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
| `✓` | Fast-forwarded |
| `·` | Already up to date (a branch that is only ahead counts as this) |
| `⚠` | Diverged: left alone |
| `-` | No upstream branch: left alone |
| `✗` | The update, or the fetch, failed |

| Argument / Flag | Description |
|-----------------|-------------|
| `repo-name` | Refresh only this repository |
| `--dry-run` | Prints a notice only; see the warning above |

The dashboard server's scheduled job does more than this: it runs [`arc sync`](../sync/) on every tracked repository, which can stash, rebase, push with `--force-with-lease` and delete merged branches.
