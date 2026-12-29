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

The checked-out branch is fast-forwarded with the same protections as [`arc pull`](../pull/): uncommitted changes to files that the update does not change stay, and a changed, untracked or ignored file where the update writes, or a checked-out submodule that it would replace, makes that branch fail with the names of the files. Your merge strategy settings are ignored. A refresh never clears the blocked state of a repository: only [`arc sync`](../sync/) does.

With `--dry-run` it does not fetch or move any branch. It reports which branches would be fast-forwarded (`would fast-forward (N behind)`), judging from the tracking refs as of the last fetch, so commits pushed since then are not shown.

{{< cli "refresh" >}}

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

The dashboard server's scheduled job does more than this: it runs [`arc sync`](../sync/) on every tracked repository, which can rebase, push with `--force-with-lease` and delete merged branches.
