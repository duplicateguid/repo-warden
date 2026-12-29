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

## Card Badges

```
GET /api/prs/badges
```

The open pull request of the branch checked out in each repository, in one request and without running `git` or `gh`. Answers come from the list above and from earlier [lookups of a branch](../repositories/#pull-request-of-a-branch); a list older than `pr_cache_ttl_minutes` is fetched again in the background, and `refresh.pr.complete` is [sent](../websockets/) when it has been.

```json
{ "badges": { "<repository id>": { "branch": "login", "pr": { "number": 42, "title": "feat: add login" } } } }
```

`pr` has the fields of a branch's pull request, and is `null` when the branch is known to have none. A repository that is absent has no cached answer, or is not on GitHub: ask for it by itself. The list's searches cover only pull requests you wrote, are assigned or are asked to review, so another author's is found by that lookup. A pull request from a fork is matched to a branch from the list only when you wrote it.

## Bulk Action

```
POST /api/prs/bulk-action
```

`action` is `auto-approve` or `auto-complete` (auto-merge).

```json
{ "action": "auto-approve", "prs": [{ "repo": "user/repo", "number": 42 }] }
```

Returns `{ "results": [{ "repo": "user/repo", "number": 42, "ok": true }] }`, with `error` on a failure. `400` for an unknown action or an empty list.
