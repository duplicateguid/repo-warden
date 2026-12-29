+++
title = "arc pull"
description = "Pull one or all tracked repositories."
icon = "download"
draft = false
toc = true
weight = 230
tags = ["cli", "git", "sync"]
+++

## `arc pull [repo-name] [--all]`

Runs `git fetch --all --prune` and then brings the current branch up to its upstream as `git pull` would: your git settings (`pull.rebase`, `pull.ff`) decide whether it merges or rebases.

{{< cli "pull" >}}

Here `web-client` is on a branch that was deleted on the remote; [`arc sync`](../sync/) handles that case.

```bash
arc pull atlas-api
```

- `arc pull atlas-api`: one repository

| Argument / Flag | Description |
|-----------------|-------------|
| `repo-name` | Repository to pull (see [naming a repository](../../cli-reference/#naming-a-repository)) |
| `--all` | Pull every tracked repository |

One of `repo-name` or `--all` is required. A failed single pull prints git's error and exits non-zero.
