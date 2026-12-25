+++
title = "arc status"
description = "Show the status of all tracked repositories."
icon = "checklist"
draft = false
toc = true
weight = 220
+++

## `arc status`

Show the status of all tracked repositories in a table.

```bash
arc status
```

**Output:** A lipgloss-styled table with columns:

| Column | Description |
|--------|-------------|
| **NAME** | Repository name (directory basename) |
| **BRANCH** | Current checked-out branch |
| **STATUS** | One of: `✓ Clean`, `● Uncommitted`, `↑ Ahead`, `↓ Behind`, `⇅ Diverged`, `✗ Conflict` |
| **↑** | Commits ahead of upstream |
| **↓** | Commits behind upstream |
| **Δ** | Number of uncommitted file changes |

A summary line above the table shows aggregate counts per status category.

If no repos are tracked, it prints a hint to run `arc scan`.

## Status Definitions

| Status | Meaning |
|--------|---------|
| **Clean** | Working tree matches HEAD and upstream — nothing to do |
| **Uncommitted** | Working tree has modified, added, or deleted files not yet committed |
| **Ahead** | Local branch has commits not yet pushed to upstream |
| **Behind** | Upstream has commits not yet pulled into local branch |
| **Diverged** | Local and upstream have diverged (both ahead and behind) |
| **Conflict** | Merge conflicts detected (unmerged paths in `git status`) |

Status is determined by priority: Conflict > Uncommitted > Diverged > Ahead > Behind > Clean.
