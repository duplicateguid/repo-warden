+++
title = "Pull Requests"
description = "What the dashboard shows for pull requests and how long it caches them."
icon = "merge"
draft = false
toc = true
weight = 450
tags = ["configuration", "pull-requests"]
+++

Change these in **Settings → Pull Requests**.

| Key | Type | Default |
|-----|------|---------|
| `pr_display` | mapping | every field `true` |
| `pr_layout` | string | `current` |
| `pr_expanded_view` | boolean | `false` |
| `pr_cache_ttl_minutes` | integer | `120` |

`pr_layout` and `pr_expanded_view` apply to the Ledger [skin](../appearance/) only. The Tarot skin lists one pull request per line with its own filters and grouping, and Settings hides both options under it.

## `pr_display`

Which optional details of a pull request are shown. The PR number is always shown. Under Tarot, these hide columns of the list.

| Field | Shows |
|-------|-------|
| `review_decision` | Approved, changes requested or review required |
| `ci_status` | Pass, fail or pending indicator |
| `diff_stats` | Lines added and removed |
| `age` | Time since the pull request was opened |
| `target_branch` | Base branch |
| `draft` | Draft marker |

```yaml
pr_display:
  target_branch: false
```

Fields you leave out stay on.

## `pr_layout`

| Value | Name | Description |
|-------|------|-------------|
| `current` | Current | All details in one compact pill |
| `a` | Refined List | Same density, fixed order, CI pill first |
| `b` | Cards | One card per pull request, with more space |
| `c` | Status Grid | Aligned columns, for scanning CI status |

Any other value is treated as `current`.

## `pr_expanded_view`

Shows the first lines of each pull request's description below its title.

## `pr_cache_ttl_minutes`

How long the cross-repository pull request list is cached before it is fetched again. It also limits how long the pull request on a repository card is remembered. `0` or less means the default. The Settings field accepts 5 to 1440.
