+++
title = "Configuration"
description = "Read and change the configuration and list Copilot models."
icon = "settings"
draft = false
toc = true
weight = 307
tags = ["api", "configuration", "ai"]
+++

## Get

```
GET /api/config
```

Returns the whole configuration, with the keys described under [Configuration](../../configuration/).

## Update

```
PUT /api/config
```

Only the keys sent are changed. Accepted: `repos` (paths or objects), `scan_roots`, `pinned_repos`, `auto_sync_excluded_repos`, `server_port`, `terminal_emulator`, `editor`, `theme`, `refresh_interval`, `max_session_size_mb`, `cluster_poll_interval`, `pr_cache_ttl_minutes`, `pr_expanded_view`, `pr_layout`, `pr_display`, `worktree_auto_prune`, `daily_scan`, `assisted_rebase`, `auto_update`, `appearance`, `agent_cli`, `claude`, `copilot`, `instructions`, `jobs`. Other keys are ignored; [notification preferences](../notifications/) have their own endpoint.

```json
{ "refresh_interval": 15, "pr_layout": "c", "worktree_auto_prune": true }
```

Returns the updated configuration; `400` for invalid JSON.

- `pr_display` and `appearance` are replaced as a whole, so send every field.
- `appearance.skin` is `ledger` or `tarot`. Without it, the old `card_style` decides, and with neither the current skin is kept.
- `instructions.weight_budget_tokens` below 1,000 is raised to 1,000, and 0 or less is the default, 8,000. A change reads the instruction files again.
- `max_session_size_mb` of `0` turns session history off.
- `agent_cli` is `claude` or `copilot`. An invalid `claude.model` or `copilot.model` is reset to its default.

## Copilot Models

```
GET /api/copilot/models
```

```json
{ "models": [{ "id": "auto", "name": "Auto" }], "configured": "auto", "resolved": "auto", "corrected": false, "source": "cli" }
```

`resolved` is the model that will be used; `corrected` means the configured one is no longer offered. `source` is `cli` (live), `stale` (expired cache) or `fallback` (built-in list); only `cli` can correct a model.
