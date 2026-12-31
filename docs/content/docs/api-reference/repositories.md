+++
title = "Repositories"
description = "List, update and open tracked repositories."
icon = "folder"
draft = false
toc = true
weight = 302
tags = ["api", "repositories"]
+++

`:id` is the repository's `id` from the list. An unknown one gets `404`.

| Method and path | Does | Returns |
|-----------------|------|---------|
| `GET /api/repos` | Lists tracked repositories | Array of repositories |
| `GET /api/repos/:id/status` | Reads one repository | Repository |
| `POST /api/repos/:id/fetch` | Fetches from the remotes | Repository |
| `POST /api/repos/:id/pull` | Pulls | Repository |
| `POST /api/repos/:id/switch-to-ssh` | Changes an HTTPS `origin` to SSH; `400` if it cannot | Repository |
| `DELETE /api/repos/:id` | **Deletes the directory from disk** and stops tracking it | `{ "deleted": "<path>" }` |

```json
[{
  "id": "home-user-Git-my-project",
  "name": "my-project",
  "path": "/home/user/Git/my-project",
  "branch": "main",
  "status": "clean",
  "lastCommit": "2h ago",
  "lastPull": "1d ago",
  "ahead": 0,
  "behind": 0,
  "uncommittedChanges": 0,
  "isGitHub": true,
  "hasGolem": false,
  "hasDocs": false,
  "headCommit": "a1b2c3d",
  "remoteUrl": "git@github.com:user/my-project.git",
  "remoteProtocol": "ssh",
  "isWorktree": false,
  "worktreeCount": 0
}]
```

`status` is `clean`, `uncommitted`, `ahead`, `behind`, `diverged`, `conflict`, `missing` (its directory is gone) or `unreadable` (git failed or did not answer in time). The list sends the last two with only `id`, `name` and `path` filled in and `branch` set to `unknown`; for `unreadable`, `error` has the reason. These fields appear only where they apply: `securitySummary`, `securityStatus`, `ecosystems`, `ecosystemPaths`, `mainRepoPath`, `worktrees` (see [Worktrees](../worktrees/)), `version` and [`syncBlocked`](#blocked-repositories). `worktreeCount` (linked worktrees) and `worktreeState` (the most urgent [state](../familiars/#states)) are sent by the list only.

## Blocked repositories

A repository has `syncBlocked` when the last sync that reached an outcome found something to sync, and files in the working tree stopped it. The list and every response that sends a repository object carry it.

```json
{ "reason": "uncommitted", "branch": "feat/login", "detail": "...", "files": ["cmd/main.go"], "fileCount": 1, "since": "2026-04-03T12:00:00Z" }
```

| `reason` | The files that stop the sync |
|----------|------------------------------|
| `uncommitted` | Tracked files with changes |
| `in-the-way` | Untracked or ignored files where the update writes |
| `hidden` | Files marked assume-unchanged |
| `partial` | Files of an update that stopped part-way |

`files` holds at most 10 paths from the top of the repository, and `fileCount` counts all of them. `since` is when the repository became blocked. Only a sync that ends as `synced`, `unchanged` or `cleaned` clears it, whether the daemon or `arc sync` ran it: not one that is skipped or fails, and not a clean working tree. Removing the repository from Arcanum deletes it too.

## One change at a time

Sync, pull, amend, branch refresh, [worktree removal and prune](../worktrees/) hold the repository while they run, and so does the scheduled sync. A request for a checkout that is held does not queue: a sync answers `200` with a `result` of `status` `skipped`, `detail` `already syncing` and `busy` `true`, and the others answer `409` with the error `already syncing`. A request for another worktree of the same repository waits its turn, so it can take longer. Closing the request while it waits gives up; a change that has started runs to its end, or until the daemon [stops](../system/#health-and-version). An [`arc` command](../../cli-reference/) run beside the server is not held off.

While an [agent has a rebase](../../cli-reference/sync/#assisted-rebase), amend, pull, branch refresh, delete and worktree removal answer `409` with `an agent is resolving a rebase in this repository; cancel that first` (for worktree removal, after `the worktree was not removed, because `), a prune skips the worktree, and a sync is `skipped` as for any rebase in progress.

## Sync Repository

```
POST /api/repos/:id/sync
```

Syncs according to the current branch:

- **Default branch** (`main`, `master`, `release/*`): fetch with prune and fast-forward.
- **Branch whose remote was pruned after a merge**: check out the default branch and delete the stale local branch, unless it is [kept](../../cli-reference/sync/#merged-branches).
- **Branch with a live remote**: rebase onto `origin/<branch>` if others pushed to it, rebase onto the default branch, then push with `--force-with-lease`. A conflict with the remote branch, or a remote change that would be lost, gives `skipped`; a conflict with the default branch gives `failed`. Nothing is pushed.

```json
{ "result": { "status": "synced", "detail": "rebased onto origin/main" }, "repo": { "id": "home-user-Git-my-project" } }
```

`status` is `synced`, `unchanged`, `cleaned`, `skipped`, `failed` or `blocked`. `blocked` means that files in the working tree stop the sync until you deal with them: `result.blocked` then says which and why, as [`syncBlocked`](#blocked-repositories) does. `synced` means that the branch was updated or pushed, and `unchanged` that nothing was updated or pushed. A default branch with commits that are not on the remote is `unchanged` too, since a sync does not push it. `repo` is a full repository object.

The optional body `{ "retryRebase": true }` hands a conflict to an agent again after one failed at it; it does something only with [`assisted_rebase`](../../configuration/repositories-and-sync/#assisted_rebase) on. `400` for a body that is not JSON.

A sync that changed something is followed by a [security scan](../sync-and-scan/#what-follows-a-sync). See also [Sync and Scan](../sync-and-scan/).

## Assisted rebase

```
GET    /api/repos/:id/rebase-assist
DELETE /api/repos/:id/rebase-assist
```

`GET` returns the repository's [assisted rebase](../../cli-reference/sync/#assisted-rebase): the job that waits for an agent or has one, or the last that ended. It returns `{}` when there has been none since the daemon started.

```json
{ "job": { "repoId": "home-user-Git-my-project", "status": "resolving", "branch": "feat/login",
  "files": ["cmd/main.go"], "agentCli": "claude", "model": "default", "output": [],
  "error": "", "startedAt": "2026-04-03T12:00:00Z" } }
```

`status` is `queued`, `resolving`, `ended` (the agent exited without an error, or none was run because no rebase was under way any more; neither says that the result was accepted), `failed` or `stopped`. `files` are those in conflict when the rebase was handed over, `output` the last 200 lines of the agent, and `error` why it failed or was stopped. `agentCli` and `model` are empty until the agent starts.

`DELETE` cancels a job that is queued or resolving and answers `202` with it, before the rebase is rolled back. `404` when there is none, and for an unknown repository.

## Refresh Branches

```
POST /api/repos/:id/refresh-branches
```

Fetches all remotes with prune and fast-forwards every eligible local branch, like `arc refresh`.

```json
{ "path": "/home/user/Git/my-project", "branches": [{ "name": "main", "upstream": "origin/main", "status": 0, "detail": "" }] }
```

Branch `status`: `0` updated, `1` up to date, `2` skipped (diverged), `3` no upstream, `4` error. A failure that stops the whole repository is in a top-level `error`.

## Last Commit and Amend

```
GET  /api/repos/:id/last-commit   # { "message": "feat: add login" }
POST /api/repos/:id/amend
```

Amend stages all changes, amends the last commit and, by default, force pushes. Body: `push` (default `true`) and `message` (empty keeps the current one).

```json
{ "push": false, "message": "fix: correct a typo" }
```

The response is the repository object plus `lastCommitMessage` and `pushed`.

## Pull Request of a Branch

```
GET /api/repos/:id/pr?branch=
```

`branch` defaults to the current branch. `{ "pr": null }` when there is none or the remote is not GitHub.

The answer comes from the cached [pull request list](../pull-requests/#list) when the branch is in it; a remote whose URL gives no `owner/repo`, such as an SSH host alias, is in no list. Otherwise `gh pr view` is asked, and what it says, no pull request included, is remembered until the list is next fetched or for `pr_cache_ttl_minutes`, whichever is sooner. `503` when `gh` is needed and not installed.

For every repository at once, use [Card Badges](../pull-requests/#card-badges).

```json
{ "pr": { "number": 42, "title": "feat: add login", "state": "OPEN", "url": "https://github.com/user/repo/pull/42",
  "reviewDecision": "APPROVED", "checkStatus": "pass", "headBranch": "login", "baseBranch": "main",
  "isDraft": false, "createdAt": "2026-03-30T10:00:00Z", "additions": 42, "deletions": 18 } }
```

## Open Terminal

```
POST /api/repos/:id/terminal
```

Opens a window of the configured [terminal emulator](../../configuration/). The optional body `{ "path": "<worktree path>" }` opens one of the repository's worktrees; the path must be one [List Worktrees](../worktrees/#list-worktrees) returns.

```json
{ "method": "terminal-emulator", "terminal": "ghostty" }
```

`404` when `path` is not a worktree of this repository, `409` when its directory is gone, `500` when the terminal cannot start.

## Open in Editor

```
POST /api/repos/:id/open-in-editor
```

Opens the repository in the configured [editor](../../configuration/repositories-and-sync/#editor). The optional body `{ "path": "docs/index.md" }` opens a file or directory inside it: relative to the repository, or absolute.

```json
{ "editor": "nvim", "terminal": "ghostty" }
```

`terminal` is there only when the editor runs in a terminal window. `400` when `path` leads out of the repository, also through a symbolic link, `404` when it does not exist, `409` when no editor is set or the setting cannot be read, `500` when the editor cannot start.

## Open a Worktree in the Editor

```
POST /api/repos/:id/worktrees/open-in-editor
```

Opens one of the repository's worktrees in the configured editor, wherever it lies. The optional body `{ "path": "<worktree path>" }` names it; the path must be one [List Worktrees](../worktrees/#list-worktrees) returns, and without it the repository opens. The answer is as for [Open in Editor](#open-in-editor). `404` when `path` is not a worktree of this repository, `409` when its directory is gone or no editor is set, `500` when the editor cannot start.

## Card Labels

The label on a repository's Tarot card. `custom` is typed by you, `suggested` is written by the AI CLI.

| Method and path | Does |
|-----------------|------|
| `GET /api/repo-labels` | Stored labels keyed by repository ID; repositories without one are absent |
| `PUT /api/repos/:id/label` | Sets `custom` and/or `suggested`; an absent field is kept, `""` clears it |
| `POST /api/repos/:id/label/suggest` | Asks the AI CLI for a suggestion and stores it; `502` if it fails |

```json
{ "custom": "the watcher", "suggested": "The Builder" }
```

Labels are trimmed and cut to 40 characters. `PUT` and `suggest` return the stored label.
