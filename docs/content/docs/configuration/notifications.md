+++
title = "Notifications"
description = "Which notifications you get, and how they are grouped."
icon = "notifications"
draft = false
toc = true
weight = 480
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

| Category | Covers |
|----------|--------|
| `refresh` | Git sync runs and divergence |
| `security` | Vulnerability scans and automated fixes |
| `command` | Long-running command completion |
| `system` | Daemon, self-update and agent sessions waiting for you |

Each category has:

| Field | Default | Description |
|-------|---------|-------------|
| `enabled` | `true` | Whether the category is delivered at all |
| `min_severity` | `info` | Lowest severity delivered: `info`, `warning` or `error` |
| `include_success` | `true` | Whether success notifications are delivered, whatever `min_severity` says |
| `desktop` | `false` | Whether it may raise desktop notifications |

## `digest`

| Field | Default | Description |
|-------|---------|-------------|
| `enabled` | `true` | Collect a window's notifications into one summary per category |
| `window` | `2m` | `30s`, `2m`, `5m` or `15m`; anything else becomes `2m` |
| `break_out_errors` | `true` | Deliver errors at once |
| `include_desktop` | `true` | Summarise desktop popups too |

The summary replaces the interruptions only: the notification panel still lists each notification.

## Older configs

Files with the global `min_severity` or `browser_notify` keys, bare category names in `muted_types`, or a `success` severity are converted automatically and keep behaving as before.
