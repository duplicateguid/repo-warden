+++
title = "Notifications"
description = "Which notifications you get, and how they are grouped."
icon = "notifications"
draft = false
toc = true
weight = 480
tags = ["configuration", "notifications", "digest"]
+++

Change these in **Settings → Notifications**. In the file they live under `notification_preferences`:

```yaml
notification_preferences:
  schema_version: 1
  enabled: true
  categories:
    refresh:  { enabled: true, min_severity: info,    include_success: false, desktop: false }
    security: { enabled: true, min_severity: warning, include_success: true,  desktop: true }
  muted_types:
    - command.complete
  digest:
    enabled: true
    window: 5m
    break_out_errors: true
    include_desktop: false
  desktop_when_hidden: true
  collapse_repeats: true
```

When you write this block by hand:

- Keep `schema_version: 1`. Without it the file is treated as one from an older release, and `include_success` is rewritten from `min_severity`.
- Give all four fields for each category you list: an omitted one is read as `false` (or `info` for `min_severity`). Categories you do not list keep their defaults.

## Top-level keys

| Key | Default | Description |
|-----|---------|-------------|
| `schema_version` | `1` | Format version; do not change it |
| `enabled` | `true` | Master switch: off means no toasts, desktop popups or bell badge |
| `categories` | see below | Delivery rules for each category |
| `muted_types` | `[]` | Event types to suppress, such as `security.scan.failed`. Not category names |
| `digest` | see below | Roll-up of bursts |
| `desktop_when_hidden` | `true` | Raise desktop notifications only while the Arcanum tab is hidden |
| `collapse_repeats` | `true` | Fold repeats of the same event on the same repository, when digest mode is off |

## `categories`

| Category | In the dashboard | Covers | Event types |
|----------|------------------|--------|-------------|
| `refresh` | **Git** | Sync runs, divergence, blocked repositories and assisted rebases | `refresh.complete`, `refresh.error`, `refresh.diverged`, `refresh.blocked`, `refresh.rebase.handed_over`, `refresh.rebase.resolved`, `refresh.rebase.rolled_back` |
| `security` | **Security** | Vulnerability scans and automated fixes | `security.scan.complete`, `security.scan.failed`, `security.fix.complete`, `security.fix.failed` |
| `command` | **Commands** | Long-running command completion | `command.complete` |
| `job` | **Jobs** | [Background jobs](../../dashboard/jobs/) other than commands that failed, were interrupted or ran long | `job.ended` |
| `system` | **System** | Daemon, self-update and agent sessions waiting for you | `system.update`, `session_waiting` |

The event types are the values `muted_types` accepts. A `refresh.blocked` has `error` severity and names the first of the files that stop the sync. It is raised when a repository becomes [blocked](../../api-reference/repositories/#blocked-repositories), not again by each later sync, and such a sync raises no `refresh.error`. A `refresh.diverged` is raised by auto-refresh for a branch that a sync left alone because it and the branch it was to be updated from (its branch on `origin`, or the default branch) both have commits of their own; it names that branch and what it diverged from. A repository skipped for any other reason, such as being frozen, having no upstream or being in the middle of a merge, raises none. A rebase onto the default branch that stops on a conflict is reported as `refresh.error`, not `refresh.diverged`. One is raised for the default branch when the clean-up of a merged branch leaves it not updated because it has commits of its own. A command is reported only when it was run from the dashboard and took 30 seconds or more, also one that ran as a [background job](../../dashboard/jobs/), unless you cancelled it; a failed one is a `command.complete` with `error` severity.

A `job.ended` is raised for a cantrip that ran as a [background job](../../dashboard/jobs/) and failed, was interrupted or ran for 30 seconds or more, and for every job of another kind, commands apart, however long it took: `success` if it succeeded, `error` if it failed and `warning` if it was interrupted. A job that you cancelled raises nothing, and nor does a cancelled command job.

The [assisted rebase](../../cli-reference/sync/#assisted-rebase) raises `refresh.rebase.handed_over` (`info`) when an agent gets a conflict, `refresh.rebase.resolved` when the result was pushed (`success`, or `warning` if submodules did not follow), and `refresh.rebase.rolled_back` when it was not: `warning` if it was not resolved, `error` if it could not be pushed or rolled back.

Each category has:

| Field | Default | Description |
|-------|---------|-------------|
| `enabled` | `true` | Whether the category is delivered at all |
| `min_severity` | `info` | Lowest severity delivered: `info`, `warning` or `error` |
| `include_success` | `true` | Whether success notifications are delivered, whatever `min_severity` says |
| `desktop` | `false` | Whether it may raise desktop notifications |

## Background scans

A scan of the [daily scan](../../dashboard/repository-detail/#daily-scan) raises `security.scan.complete` as a notification only when it finds more vulnerabilities than the last completed scan did; for a repository with no completed scan, when it finds any. Otherwise the dashboard updates when the scan completes, and no notification, toast or desktop popup appears. A failed one raises nothing either, and shows the next time the page loads the repository. These rules come before the settings on this page, which then apply to what is left.

## `digest`

| Field | Default | Description |
|-------|---------|-------------|
| `enabled` | `true` | Collect a window's notifications into one summary per category |
| `window` | `2m` | `30s`, `2m`, `5m` or `15m`; anything else becomes `2m` |
| `break_out_errors` | `true` | Deliver errors at once |
| `include_desktop` | `true` | Summarise desktop popups too |

The summary replaces the interruptions only: the notification panel still lists each notification.

A window that holds a single notification is summarised under that notification's own title. A `session_waiting` notification is never held for a digest. Windows still open when the daemon stops are delivered then.

## Older configs

Files with the global `min_severity` or `browser_notify` keys, bare category names in `muted_types`, or a `success` severity are converted automatically and keep behaving as before.
