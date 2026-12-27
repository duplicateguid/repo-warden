+++
title = "Pull Requests"
description = "Your open pull requests across repositories."
icon = "merge"
draft = false
toc = true
weight = 306
tags = ["api", "pull-requests"]
+++

## List

```
GET /api/prs?refresh=true
```

Open pull requests where you are author, assignee or reviewer. Results are cached for `pr_cache_ttl_minutes`; a stale cache is returned at once and refreshed in the background. `refresh=true` forces a fetch. `503` without `gh`.

```json
{ "prs": [{ "number": 42, "title": "feat: add login", "state": "OPEN", "url": "https://github.com/user/repo/pull/42",
    "repoFullName": "user/repo", "author": "user", "labels": [], "role": "author", "bodySnippet": "", "isTracked": true }],
  "trackedRepos": ["user/repo"] }
```

Each entry also has the fields of [a branch's pull request](../repositories/#pull-request-of-a-branch).

## Bulk Action

```
POST /api/prs/bulk-action
```

`action` is `auto-approve` or `auto-complete` (auto-merge).

```json
{ "action": "auto-approve", "prs": [{ "repo": "user/repo", "number": 42 }] }
```

Returns `{ "results": [{ "repo": "user/repo", "number": 42, "ok": true }] }`, with `error` on a failure. `400` for an unknown action or an empty list.
