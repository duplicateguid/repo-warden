+++
title = "Worktrees and Familiars"
description = "Stale worktrees, automatic clean-up and agent session polling."
icon = "account_tree"
draft = false
toc = true
weight = 460
tags = ["configuration", "worktrees", "familiars", "sessions"]
+++

These settings drive [Familiars](../../plugins/familiars/), the view of your agent sessions and their worktrees.

| Key | Type | Default |
|-----|------|---------|
| `worktree_stale_after_days` | integer (days) | `7` |
| `worktree_auto_prune` | boolean | `false` |
| `familiar_poll_interval` | integer (seconds) | `3` |

## `worktree_stale_after_days`

A worktree with unpushed or uncommitted work, no live agent session, and a last commit at least this old counts as at risk instead of parked. `0` or less means the default. It can be set only in the file.

## `worktree_auto_prune`

When on, the scheduled sync and [`arc sync`](../../cli-reference/sync/) remove each successfully synced repository's landed and orphaned worktrees afterwards, by the same rules as [prune on the dashboard](../../plugins/familiars/#what-prune-keeps). Parked worktrees are never removed. With [`refresh_interval: 0`](../repositories-and-sync/#refresh_interval) there is no scheduled sync.

**A removed worktree takes its git-ignored files (build output, a local `.env`) with it.**

It is the **Remove stale worktrees automatically** toggle in **Settings → General**.

## `familiar_poll_interval`

How often the daemon reads the live Claude Code sessions from `~/.claude/sessions`, so the dashboard can show session changes and notify you when one is waiting. `0` or less means the default. It can be set only in the file, and needs no restart.
