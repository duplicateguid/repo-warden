+++
title = "arc scan"
description = "Discover git repositories under a directory and track them."
icon = "search"
draft = false
toc = true
weight = 210
+++

## `arc scan <path>`

Recursively discover git repositories under a directory and add them to the tracked list.

```bash
arc scan ~/Git
arc scan /home/user/work
```

**How it works:** Walks the directory tree looking for `.git/` directories. Each discovered repo is added to the config file if not already present, and the path is registered as a scan root so the dashboard's **Scan for Repos** button rescans it. Nested git repos (e.g., submodules) are each tracked individually. A path that does not exist is an error and nothing is registered. Tracked repositories under the path that are no longer found are removed.

A running daemon picks the change up on its own — no `arc daemon restart` is needed, and the dashboard's repo list refreshes the next time its tab regains focus (or within 30 seconds).

**Output:** A styled list of all discovered repos with `NEW` badges on newly added ones and `GONE` badges on removed ones, plus a summary count.

| Argument | Required | Description |
|----------|----------|-------------|
| `path` | Yes | Directory to scan recursively |
