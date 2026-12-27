+++
title = "Pull Requests"
description = "Your open pull requests across all repositories."
icon = "merge"
draft = false
toc = true
weight = 153
tags = ["dashboard", "pull-requests"]
+++

Pull Requests lists, in one place, the open GitHub pull requests that you wrote, that are assigned to you, or that ask for your review. Open it with its icon in the top bar. It uses the [GitHub CLI](https://cli.github.com/), which must be signed in.

![The Pull Requests view: pull requests from several repositories with review state, checks and size](../../../screenshots/pull-requests.jpg)

The subtitle counts the pull requests shown. The list refreshes by itself; how long results are cached is set by `pr_cache_ttl_minutes` (see [Pull request settings](../settings/#pull-requests)).

## Filter

| Control | What it does |
|---------|--------------|
| Search box | Matches title, repository, author, branch or `#number` |
| Hide failing (eye icon) | Leaves out pull requests whose checks fail. Remembered by the browser |
| Refresh | Reads the list from GitHub again, ignoring the cache |

A title always opens the pull request on GitHub.

## Tarot style

The list is one table. Chips above it show how many pull requests are in each state and filter to it: All, Draft, Checks failing, Changes requested, Ready to merge and Awaiting review. A pull request gets the first of those states that applies.

**Group by** arranges the rows as **Mine/theirs** (the default), **Repository** or **State**.

## Ledger style

Pull requests are grouped by repository. Select a row to mark it. The layout is chosen with **List Layout** in [Settings](../settings/#pull-requests): the current layout, Refined List, Cards or Status Grid.

## Approve and merge several

While Dependabot has open pull requests:

- **Dependabot only** shows just those, and selects the ones whose checks pass.
- With rows selected, **Approve (n)** approves them and **Auto-merge (n)** turns on auto-merge for them.

In the Tarot style these buttons act only on the selected rows you can see.

## Choose what is shown

[Settings > Pull Requests](../settings/#pull-requests) turns the review decision, CI status, diff size, age, target branch and draft status on or off.
