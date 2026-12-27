+++
title = "arc scan"
description = "Discover git repositories under a directory and track them."
icon = "search"
draft = false
toc = true
weight = 210
tags = ["cli", "repositories", "scan"]
+++

## `arc scan <path>`

Searches a directory tree for git repositories and adds them to the tracked list.

```console
$ arc scan ~/Git
  Arcanum — Git Repository Manager

  Scanning /home/dev/Git

  • /home/dev/Git/atlas-api
  • /home/dev/Git/billing-service
  • /home/dev/Git/docs-site
  • /home/dev/Git/web-client
  • /home/dev/Git/mobile-app  GONE 

  Found 4 repositories (0 new, 1 removed)
```

- The path is also remembered as a scan root, so the dashboard's **Scan for Repos** button rescans it.
- Tracked repositories under the path that are no longer found are dropped from the list (marked `GONE`). Nothing on disk is deleted.
- A path that does not exist, or is not a directory, is an error and changes nothing.
- The search stops at each repository it finds, so repositories nested inside one (submodules, for example) are not tracked. Linked worktrees are not tracked on their own.
- Hidden directories and `node_modules`, `vendor`, `dist`, `build`, `target`, `venv` and `__pycache__` are skipped.

A running daemon picks up the change without a restart.

| Argument | Required | Description |
|----------|----------|-------------|
| `path` | Yes | Directory to search. `~` is expanded. |
