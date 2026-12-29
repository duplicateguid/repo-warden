+++
title = "arc pr"
description = "Show open GitHub pull requests for tracked repositories."
icon = "merge"
draft = false
toc = true
weight = 250
tags = ["cli", "pull-requests"]
+++

## `arc pr [repo-name] [--all]`

Shows the open pull request for the current branch of each tracked repository. Merged and closed pull requests are not shown. It needs the [GitHub CLI](https://cli.github.com), installed and authenticated (`gh auth login`).

{{< cli "pr" >}}

```bash
arc pr
arc pr atlas-api
```

- `arc pr`: only repositories with an open PR
- `arc pr atlas-api`: one repository

| Argument / Flag | Description |
|-----------------|-------------|
| `repo-name` | Show only this repository |
| `--all` | Also list repositories with no open PR or not hosted on GitHub |

| Field | Values |
|-------|--------|
| Review | `✓ Approved`, `✗ Changes Requested`, `⏳ Review Required` (omitted if none) |
| Checks | `CI ✓`, `CI ✗`, `CI ⏳` (omitted if there are no checks) |

Long titles are shortened. Each repository has a 15 second limit, so one unreachable remote does not stall the list.
