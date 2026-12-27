+++
title = "arc refresh"
description = "Fetch all remotes and fast-forward eligible branches."
icon = "refresh"
draft = false
toc = true
weight = 260
+++

## `arc refresh [repo-name]`

Fetch all remotes and fast-forward every eligible local branch. The dashboard server's scheduled background job does more than this: it runs [`arc sync`](../sync/) on every tracked repository, which can stash, rebase, push with `--force-with-lease` and delete merged branches.

```bash
# Refresh all tracked repos
arc refresh

# Refresh a single repo
arc refresh my-project

# Preview what would be updated
arc refresh --dry-run
```

**Dry run:** `--dry-run` does not fetch or move any branch. It reports which branches would be fast-forwarded, judging from the tracking refs as of the last fetch, so commits pushed since then are not shown.

**How it works:** For each repo, a real run runs `git fetch --all --prune`, then iterates every local branch. Branches that are behind their upstream and have no local divergence are fast-forwarded. Diverged branches are safely skipped.

| Argument / Flag | Required | Description |
|-----------------|----------|-------------|
| `repo-name` | No | Name or path of a single repo to refresh (default: all) |
| `--dry-run` | No | Show what would be updated without making changes |

**Branch update rules:**

| Condition | Action |
|-----------|--------|
| No upstream tracking branch | Skip (shown as `-`) |
| Diverged (ahead and behind) | Skip with warning (`⚠`) |
| Already up to date | Skip (shown as `·`) |
| Behind upstream (current branch) | `git pull --ff-only` |
| Behind upstream (other branch) | `git branch -f <name> <upstream>` |
