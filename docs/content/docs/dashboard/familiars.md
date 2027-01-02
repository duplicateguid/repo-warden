+++
title = "Using Familiars"
description = "Find the agent sessions that need you and tidy up finished worktrees."
icon = "pets"
draft = false
toc = true
weight = 154
tags = ["dashboard", "familiars", "sessions", "worktrees", "ai"]
+++

Familiars shows every live agent session and linked worktree across your repositories in one table. Open it with its icon, or select the Summons count in the top bar to see only the sessions waiting for you. It is on by default and can be turned off with the `familiars` aspect.

This page covers day-to-day use of its **Sessions** tab. The other tabs are about [background jobs](../jobs/#the-jobs-tab), where they are available, and [instruction files](../instructions/). For what each state means, which sessions are seen and how to configure the feature, see [Familiars](../../plugins/familiars/).

![The Familiars view grouped by lineage, with the details of the selected row beside the table](../../../screenshots/familiars.jpg)

## Narrow down the list

| Control | What it does |
|---------|--------------|
| State chips | Show one state: Needs you, Active, Resting, At risk, Parked, Landed or Orphaned |
| Search box | Matches the session name, directory, repository, branch or path |
| Repository chip | Appears when you come from a repository. Select it to show every repository again |
| **Group by** | Lineage (the default), State, Repository or Origin |
| Refresh | Reads sessions and worktrees again. The times beside it say how old the data is |

The address keeps the filters, grouping and selected row, so you can bookmark a view.

**Lineage** shows which session started which, as trees under **Started by a session**. A row with a parent is indented under it, and the button beside a parent's name collapses its tree. With a state chip, a repository chip or a search, the rows above a match stay in place, faded, and the headings count them apart. Rows with no known parent and nothing under them come under **No known parent**. See [Lineage](../../plugins/familiars/#lineage) for where this information comes from.

## Act on one row

The most urgent row is selected to start with. Click a row, or move with the arrow keys; `Enter` or a double-click opens it. The pane beside the table, or below it in a window under 900 pixels wide, describes the selection: the session, the worktree, its pull request and whether clean-up would remove it.

| Button | What it does |
|--------|--------------|
| **Open** | Opens the session: in the Claude desktop app if it runs there, otherwise in a terminal |
| **Open terminal** | Opens a terminal in the worktree |
| **Open in editor** | Opens the worktree in your [editor](../settings/#general) |
| **Copy path** | Copies the directory |
| **Remove** | Removes the worktree after you confirm. The branch is not deleted |

A button that does not apply is disabled, and its tooltip says why. A worktree with a live session cannot be removed, and neither can a repository's main checkout. One with uncommitted changes, or one that is locked, is force-removed, and the confirmation says so.

## Sessions started by Arcanum

An [agent session](../instructions/#working-with-an-agent) that you start from Arcanum runs in a [job](../jobs/) and is marked **job** here. It is listed under its repository, also when it runs in the main checkout. Once it has ended it stays, as a parked row, for as long as the job is kept: 14 days, or until you dismiss it.

The pane has the buttons of the job: **Open terminal** and **End** while it runs, **Resume** (Claude only) and **Dismiss** once it has ended. **Open terminal** and **Resume** show the session in the terminal at the foot of the page. So does `Enter` or a double-click. **New terminal** opens a separate terminal in the worktree.

Copilot keeps no list of its sessions, so only those that Arcanum started are shown.

## Select and remove several

`Ctrl`-click (`Cmd`-click) or `Space` marks a row, and `Shift`-click marks a range. `Esc` returns to one. Only rows whose worktree can be removed can be marked.

The pane lists what you marked, with **Remove N**. When one of them needs force, **Force remove N** is offered too. You confirm once. Any that fail stay marked, so you can retry or force them.

## Clean up

{{< notice warning >}}
Removing a worktree also deletes the files in it that git ignores, such as local settings and build output.
{{< /notice >}}

**Clean up (N)** appears beside the refresh button when there are landed or orphaned worktrees. With only parked worktrees that have nothing to lose (clean, with nothing unpushed), it reads **Clean up (N parked)**, and confirming removes them. With a repository filter the button names that repository and acts on it only. It lists the repositories affected and asks you to confirm.

When there are landed or orphaned worktrees too, the confirmation can offer **Also remove N parked worktrees with nothing to lose (clean, with nothing unpushed)**, unticked by default. Worktrees with a live session are always kept. When something is kept or fails, a report says why.

Grouped by repository, each group with something to remove has its own **Prune** button.

To remove landed and orphaned worktrees automatically, turn on **Remove stale worktrees automatically** in [General settings](../settings/#general).
