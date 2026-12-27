+++
title = "API Reference"
description = "REST API endpoints served by the Arcanum dashboard server."
icon = "api"
draft = false
toc = true
weight = 300
+++

The Arcanum dashboard server (`arc daemon foreground`, or the systemd daemon) starts an HTTP server that serves both the web dashboard and a REST API. All API endpoints are under the `/api` prefix.

## Base URL

```
https://localhost:8420/api
```

The port defaults to `8420` and can be changed via config or `--port` flag. The server speaks HTTPS unless TLS is disabled (it is by default under WSL), in which case use `http://`. It listens on `127.0.0.1` unless `listen_address` says otherwise.

## Authentication

Every `/api` route except `/api/health` and `/api/version` requires the daemon's auth token, sent as `Authorization: Bearer <token>`. A `token` query parameter is also accepted; WebSocket routes take the query parameter only. A missing or wrong token gets `401`.

The daemon generates a new token each time it starts and injects it into the dashboard's `index.html` as `<meta name="arc-auth-token">`. That document is served with `Cache-Control: no-store`, so a restored or reopened tab always loads the current token. A tab that stays open across a daemon restart recovers without a reload: on a `401` the dashboard fetches `/` again, takes the new token and repeats the request once.

## Endpoints

### List Repositories

```
GET /api/repos
```

Returns all tracked repositories with their current git status.

**Response** `200 OK`

```json
[
  {
    "id": "home-user-Git-my-project",
    "name": "my-project",
    "path": "/home/user/Git/my-project",
    "branch": "main",
    "status": "clean",
    "lastCommit": "2h ago",
    "lastPull": "1d ago",
    "ahead": 0,
    "behind": 0,
    "uncommittedChanges": 0
  }
]
```

**Response fields:**

| Field | Type | Description |
|-------|------|-------------|
| `id` | string | Deterministic ID derived from the absolute path |
| `name` | string | Directory basename |
| `path` | string | Absolute filesystem path |
| `branch` | string | Current checked-out branch |
| `status` | string | One of: `clean`, `uncommitted`, `ahead`, `behind`, `diverged`, `conflict`, `missing` (the directory no longer exists) |
| `lastCommit` | string | Human-readable time since last commit (e.g., `"2h ago"`) |
| `lastPull` | string | Human-readable time since last fetch/pull (e.g., `"1d ago"`, `"never"`) |
| `ahead` | int | Commits ahead of upstream |
| `behind` | int | Commits behind upstream |
| `uncommittedChanges` | int | Number of modified/added/deleted files |
| `isWorktree` | bool | True if this entry is itself a linked worktree |
| `worktrees` | array | Linked worktrees (only present when more than one worktree exists). See [Worktrees](#worktrees) |
| `worktreeState` | string | The most urgent [worktree state](#familiars) in the repository. Omitted when no worktree has one. Only this list sends it |
| `worktreeCount` | int | Linked worktrees, not counting the main checkout. Only this list sends it |
| `mainRepoPath` | string | For a linked worktree, the main worktree's path |
| `isGitHub` | bool | True when the remote is on GitHub |
| `remoteUrl`, `remoteProtocol` | string | The `origin` URL and its protocol |
| `headCommit` | string | HEAD commit |
| `version` | string | Resolved repository version, when there is one |
| `hasGolem` | bool | True for a golem-managed repository |
| `hasDocs` | bool | True when the repository has a Hugo site the [docs server](#docs-server) can serve |
| `ecosystems`, `ecosystemPaths` | array, object | Detected ecosystem tags and where they were found |
| `securitySummary`, `securityStatus` | object, string | Vulnerability counts and scan state, when a scan has run |

---

### Get Repository Status

```
GET /api/repos/:id/status
```

Returns detailed status for a single repository.

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID (from the list endpoint) |

**Response** `200 OK` — Same shape as a single item from the list endpoint.

**Response** `404 Not Found`

```json
{ "error": "repository not found" }
```

---

### Delete Repository

```
DELETE /api/repos/:id
```

**Deletes the repository's directory from disk** and stops tracking it.

**Response** `200 OK`: `{ "deleted": "/home/user/Git/my-project" }`. `404` for an unknown repository, `500` if the directory cannot be removed or the config cannot be saved.

---

### Switch Remote to SSH

```
POST /api/repos/:id/switch-to-ssh
```

Rewrites an HTTPS `origin` remote to SSH, like `arc ssh`.

**Response** `200 OK` — Returns the updated repo info. `400` with the reason when the remote cannot be converted.

---

### Pull Repository

```
POST /api/repos/:id/pull
```

Runs `git pull` on the specified repository.

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID |

**Response** `200 OK` — Returns the updated repo info after pulling.

**Response** `404 Not Found`

```json
{ "error": "repository not found" }
```

**Response** `500 Internal Server Error`

```json
{ "error": "exit status 1: error message from git" }
```

---

### Fetch Repository

```
POST /api/repos/:id/fetch
```

Runs `git fetch --all` on the specified repository.

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID |

**Response** `200 OK` — Returns the updated repo info after fetching.

**Response** `404 Not Found` / `500 Internal Server Error` — Same error format as pull.

---

### Worktrees

Arcanum surfaces a repository's [git worktrees](https://git-scm.com/docs/git-worktree) grouped under the parent repo. Linked worktrees are never registered as standalone repositories.

A `WorktreeInfo` object has this shape:

```json
{
  "path": "/home/user/Git/.worktrees/my-project-feature",
  "branch": "feature/x",
  "head": "a1b2c3d",
  "isMain": false,
  "isBare": false,
  "detached": false,
  "locked": false,
  "lockReason": "",
  "prunable": false,
  "prunableReason": "",
  "merged": false,
  "status": "uncommitted",
  "uncommittedChanges": 3,
  "ahead": 2,
  "behind": 0,
  "hasUpstream": true,
  "lastCommitAt": "2026-01-10T09:00:00Z",
  "lastCommit": { "subject": "fix: retry a dropped request", "at": "2026-01-10T09:00:00Z" },
  "remoteGone": false
}
```

| Field | Type | Description |
|-------|------|-------------|
| `path` | string | Absolute path of the worktree |
| `branch` | string | Checked-out branch (empty when detached) |
| `head` | string | Short HEAD SHA |
| `isMain` | bool | True for the repository's main worktree |
| `isBare` | bool | True for a bare main worktree |
| `detached` | bool | True when HEAD is detached |
| `locked` | bool | True when the worktree is locked |
| `prunable` | bool | True when the working directory is missing/gone |
| `merged` | bool | True when the worktree's branch is already merged into the default branch |
| `status` | string | Working-tree status (same values as repo `status`) |
| `uncommittedChanges` | int | Number of modified/added/deleted files |
| `ahead`, `behind` | int | Commits against the branch's upstream; both zero without one |
| `hasUpstream` | bool | True when `ahead` and `behind` were counted against an upstream. Omitted otherwise, including after the upstream was deleted |
| `lastCommitAt` | string | Committer time of HEAD, RFC 3339. Omitted when unknown |
| `lastCommit` | object | The commit at HEAD: `subject` and `at` (as `lastCommitAt`). Omitted when unknown |
| `remoteGone` | bool | True when the upstream branch was deleted on the remote |

A worktree is **stale**, and removed by [Prune Worktrees](#prune-worktrees), when it is landed or orphaned and nothing listed there keeps it. It is landed when its branch is merged into the default branch. It is orphaned when its directory is gone or its branch was deleted on the remote, **even if the branch was never merged**: this is how a squash-merged or rebase-merged branch ends up. The branch and its commits are kept. A worktree with uncommitted changes, untracked files, conflicts or a lock is never pruned.

Removing a worktree, with either endpoint, **also deletes the files in it that git ignores**, such as build output or a local `.env`. Ignored files do not count as uncommitted changes.

#### List Worktrees

```
GET /api/repos/:id/worktrees
```

Returns the worktrees linked to the repository. The first entry is always the main worktree.

**Response** `200 OK`

```json
{ "worktrees": [ { "path": "…", "branch": "main", "isMain": true, "status": "clean" } ] }
```

Each entry is a `WorktreeInfo` that may also carry `state`, `stateSince`, `session`, `pr` and `nothingToLose`, as described under [Familiars](#familiars). A main worktree without a live session has no state.

**Response** `404 Not Found` / `500 Internal Server Error` — Same error format as pull.

#### Remove Worktree

```
DELETE /api/repos/:id/worktrees
```

Removes a linked worktree via `git worktree remove`. The branch itself is not deleted. A worktree with a live agent session in it is never removed, whatever `force` is.

**Request body:**

```json
{ "path": "/home/user/Git/.worktrees/my-project-feature", "force": false }
```

| Field | Type | Description |
|-------|------|-------------|
| `path` | string | Absolute path of the worktree to remove, as returned by [List Worktrees](#list-worktrees). Relative paths and paths through a symlink are not matched |
| `force` | bool | Remove even if the worktree is dirty or locked. It does not override a live session |

**Response** `200 OK` — Returns the refreshed `{ "worktrees": [...] }` list.

**Response** `400 Bad Request` — Missing path, or an attempt to remove the main worktree:

```json
{ "error": "the main worktree cannot be removed" }
```

**Response** `404 Not Found` — The path is not a worktree of this repository.

**Response** `409 Conflict` — The worktree was not removed because of the agent sessions, with or without `force`. Either a live session's directory is the worktree or below it (compared as written and with symlinks resolved) or is unknown, or the live sessions are not all known: the session registry could not be read, or some of its files could not be read or understood. The message then names the registry directory.

```json
{ "error": "the worktree was not removed, because a live agent session is in it; end the session first" }
```

#### Prune Worktrees

```
POST /api/repos/:id/worktrees/prune
```

Removes the worktrees that are **landed** (branch merged into the default branch) or **orphaned** (directory gone, or branch deleted on the remote), with `git worktree remove` and never `--force`.

**Request body** (optional):

```json
{ "includeParked": true }
```

| Field | Type | Description |
|-------|------|-------------|
| `includeParked` | bool | Also remove the parked worktrees with `nothingToLose` (see [Familiars](#familiars)). Default false. The scheduled clean-up and `arc sync` never set it. As with any removal, git-ignored files in the worktree are deleted |

A worktree is left in place, and listed under `skipped`, when:

- a live agent session's directory is the worktree or below it (compared as written and with symlinks resolved), or a live session's directory is unknown;
- it is a Claude subagent worktree (`.claude/worktrees/agent-*` in the main worktree) and a session is live in any worktree of the repository, since a subagent has no session of its own;
- it is locked. Arcanum's security fix job locks its worktree for as long as it works there;
- it has uncommitted changes, untracked files or conflicts. Untracked files count whatever `status.showUntrackedFiles` is set to;
- another worktree of the repository, another tracked repository or one of that repository's worktrees is inside it;
- its directory exists but git no longer recognises it as a worktree, for example because its `.git` file was deleted. `git worktree prune` in the repository drops the entry and keeps the directory;
- it is in any other state (`parked`, `at-risk`). With `includeParked`, a parked one is kept when its branch has no upstream or has commits that are not pushed;
- git refuses to remove it, for example because it changed after it was listed. The reason is then git's message.

The sessions are read again before each removal. A worktree a session has moved into since the prune started is skipped, and if the sessions can no longer be read, every worktree not yet removed is skipped with that as the reason.

The main worktree is never a candidate. A repository that is not tracked by Arcanum and sits in an ignored directory of a worktree is not detected, and is deleted with it.

**Response** `200 OK`

```json
{
  "worktrees": [],
  "removed": ["/home/user/Git/my-project-landed"],
  "skipped": [
    { "path": "/home/user/Git/my-project-feature", "reason": "a live agent session is in it" }
  ]
}
```

| Field | Type | Description |
|-------|------|-------------|
| `worktrees` | array | The refreshed worktree list, as `GET /api/repos/:id/worktrees` returns it |
| `removed` | array | Paths of the removed worktrees; `[]` when there are none |
| `skipped` | array | The linked worktrees left in place, each with `path` and `reason`; `[]` when there are none |

**Response** `400 Bad Request` — The body is not valid JSON.

**Response** `409 Conflict` — Nothing was removed, because the live sessions are not all known: the session registry could not be read, or some of its files could not be read or understood. The message names the registry directory, and the prune keeps refusing until those files are repaired or deleted.

**Response** `404 Not Found` / `500 Internal Server Error` — Same error format as pull.

---

### Familiars

A familiar is a live Claude Code session. Arcanum reads them from `~/.claude/sessions`, which is not a documented Claude Code interface, and places each one in the worktree that contains its directory.

```
GET /api/familiars
```

Returns every session and linked worktree across the tracked repositories.

While the [`familiars` aspect is disabled](../plugins/familiars/#turning-familiars-off), `available` is false, `rows` and `unattached` are empty and every count is zero. Worktree lists and `worktreeState` then carry no sessions, and states come from git alone.

**Response** `200 OK`

| Field | Type | Description |
|-------|------|-------------|
| `available` | bool | False when there is no session registry |
| `rows` | array | Sessions in tracked repositories, and linked worktrees without one, most urgent first. A main checkout appears only while it has a session |
| `unattached` | array | Sessions whose directory is in no tracked repository |
| `counts` | object | Rows and unattached sessions per state, with every state as a key |
| `sessionsCheckedAt` | string | When the session registry was last read successfully, RFC 3339. Absent if it never was |
| `worktreesReadAt` | string | The oldest worktree read among the tracked repositories, RFC 3339. Absent if none has been read |

Both times are absent while the aspect is disabled.

Each row has `id`, `state`, `stateSince`, `origin` and, where they apply, `repoId`, `repoName`, `session`, `worktree`, `pr`, `nothingToLose`, `cleanup`, `parent` and `parentName`. Sessions that share a worktree have one row each.

`id` is the same from one read and one daemon start to the next. A row with a worktree is `<repoId>:<worktree path>`, so it keeps its id when a session starts or ends there; of several sessions in one worktree, the first to start has that id and each other one has `#<session id>` after it. A session in no tracked repository has its session id. The Familiars page takes an id as its [`row` parameter](../plugins/familiars/#links-to-the-page).

`parent` is the session id (the `session.id` of another row, in `rows` or `unattached`) of the session that started this one. It comes from the Claude desktop app's session records (`~/.config/Claude/claude-code-sessions`, for desktop-app sessions started by another one) or, for a `.claude/worktrees/agent-<id>` worktree, from the location of the subagent's record under `~/.claude/projects`. Neither is a documented Claude Code interface, so a record that is missing, unreadable or of another shape gives no parent. Only session and agent ids and the session's title are read from them; no prompts, transcripts or settings are sent.

A parent that is not listed is not given as `parent`. `parentName` carries its name instead: its title in the desktop app or, without one, the name Arcanum saw when that session ran since Arcanum started. Both are omitted otherwise. The records are read on the same occasions as the git details below, including a manual refresh, not on the session poll.

A `session` has `id`, `name`, `cwd`, `status`, `statusSince`, `startedAt`, `origin`, `waitingFor` while it waits, and `hostSessionId` when the Claude desktop app runs it. `hostSessionId` is sent only when it matches `^local_[A-Za-z0-9-]{1,64}$`; `claude://code/continue?session=<hostSessionId>` opens it in the app.

The states, most urgent first, are `needs-you` (a session is waiting), `active` (busy), `resting` (idle), `at-risk` (unpushed or uncommitted work older than [`worktree_stale_after_days`](../configuration/#worktree_stale_after_days)), `parked`, `landed` (merged) and `orphaned` (directory or remote branch gone).

`nothingToLose` is `true` on a `parked` worktree that is clean (no modified, staged, untracked or conflicted files), has an upstream and is not ahead of it, has no commit that is on no remote, is not locked, holds no other worktree or tracked repository, and has no live session in it; for a subagent worktree, no live session anywhere in the repository. It is omitted otherwise. While the aspect is disabled no sessions are considered, so it is never set; a prune still reads them. A [prune](#prune-worktrees) with `includeParked` removes these worktrees.

`cleanup` says what a [prune](#prune-worktrees) without `includeParked` would do with the row's worktree. It is set on rows with a linked worktree, not on a main checkout or an unattached session.

| Field | Type | Description |
|-------|------|-------------|
| `wouldRemove` | bool | True when the prune would remove the worktree. Git can still refuse at the time, for example when the worktree changed since it was listed |
| `keptReason` | string | Why the worktree would be kept, as the prune reports it under `skipped`; when the live sessions are not all known, why nothing would be pruned. Omitted when `wouldRemove` is true |

It is decided from the cached Git details and the sessions of this request; no Git command runs for it. A parked worktree with `nothingToLose` has `wouldRemove` false: only a prune with `includeParked` removes it.

A `pr` has `number`, `url`, `state` and `isDraft`, and where the list holds them `title`, `checks` (`pass`, `fail` or `pending`, for the head commit; omitted when it has no checks) and `review` (GitHub's review decision, `APPROVED`, `CHANGES_REQUESTED` or `REVIEW_REQUIRED`; omitted when there is none).

`pr` comes from the cached [pull request list](#pull-requests-across-repositories), so only your open pull requests appear. Git details are cached too: they are read again when the repositories are listed or refreshed, when a session starts or ends, after a worktree is removed or pruned, and on a [manual refresh](#refresh-familiars).

**Response** `500 Internal Server Error` — The sessions could not be read and none are known.

---

### Refresh Familiars

```
POST /api/familiars/refresh
```

Lists the worktrees of every tracked repository again and re-reads the session registry, then publishes `familiar_changed`. It runs local git only and fetches nothing. The request has no body. A call made while a refresh is running waits for that one and gets its result instead of starting another.

A repository whose worktrees cannot be listed is logged and keeps its last read, which `worktreesReadAt` shows.

**Response** `204 No Content`

**Response** `404 Not Found` — The `familiars` aspect is disabled.

**Response** `500 Internal Server Error` — The session registry could not be read. The worktrees were still listed.

---

### Resume a Session

```
POST /api/familiars/:sessionId/resume
```

Resumes a session that has ended, with `claude --resume <id>` in a window of the configured [terminal emulator](../configuration/#terminal_emulator). The request has no body and names no path: the directory is the one the session registry recorded for that id. A session that is still running is refused, because a second process would write to the same session.

Only sessions that this daemon saw running and then end can be resumed; the 256 most recent are remembered until it restarts. The directory, the `claude` executable and the id are passed to the terminal emulator as separate arguments, never as a shell string. When the window cannot be opened, or `claude` is not found, nothing is run and the response carries the command to copy.

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `sessionId` | Id of a session, as `GET /api/familiars` reported it. Must match `^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$` |

**Response** `200 OK`

```json
{ "method": "terminal-emulator", "terminal": "ghostty" }
```

```json
{ "method": "clipboard", "command": "cd -- '/home/user/Git/my-project' && claude --resume 0f9d3c1e-58a2-4c7b-9e11-6a2b7c3d4e5f" }
```

| `method` values | Description |
|-----------------|-------------|
| `terminal-emulator` | Resumed in a new window of the emulator named by `terminal` |
| `clipboard` | Nothing was run; `command` is the command to paste into a terminal |

**Response** `400 Bad Request` — The id is not in the accepted form.

**Response** `404 Not Found` — No session with this id is known to have ended, or the `familiars` aspect is disabled.

**Response** `409 Conflict` — The session is still running. `code` is then `session_live`, and `error` names its process id and directory:

```json
{ "error": "This session is already running: process 4242 in /home/user/Git/my-project", "code": "session_live" }
```

Without a `code`: a window was opened for this session in the last 30 seconds, and it has not yet shown as running; or the session belongs to the Claude desktop app, or its directory is unknown or gone. Also returned, in place of a `clipboard` response, when the directory has a character other than letters, digits, spaces and `/._-+=:,@%`: quoting differs between shells, so no command is offered for such a path.

**Response** `503 Service Unavailable` — The sessions could not all be read, or there is no session registry, so this one may still be running.

---

### Refresh Branches

```
POST /api/repos/:id/refresh-branches
```

Fetch all remotes with prune and fast-forward every eligible local branch in the specified repository. This is the same operation performed by `arc refresh`. The scheduled background job does more: it runs the smart sync of [Sync Repository](#sync-repository) on every tracked repository (see [`arc sync`](../cli-reference/sync/)).

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID |

**Response** `200 OK`

```json
{
  "path": "/home/user/Git/my-project",
  "branches": [
    { "name": "main", "upstream": "origin/main", "status": 0, "detail": "..." },
    { "name": "dev", "upstream": "origin/dev", "status": 1, "detail": "..." }
  ]
}
```

`status` is a number: `0` updated, `1` up to date, `2` skipped (diverged), `3` no upstream, `4` error. A failure that stops the whole repository (such as a failed fetch) is reported in a top-level `error` string.

---

### Amend & Force Push

```
POST /api/repos/:id/amend
```

Stage all changes, amend the last commit, and optionally force push.

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID |

**Request body:**

```json
{
  "push": true,
  "message": "optional new commit message"
}
```

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `push` | bool | `true` | Whether to force push after amending |
| `message` | string | `""` | New commit message (empty = keep existing) |

**Response** `200 OK`

The full repo info (as in the list endpoint) plus `lastCommitMessage` and `pushed`:

```json
{
  "id": "home-user-Git-my-project",
  "name": "my-project",
  "branch": "feature-branch",
  "status": "ahead",
  "lastCommitMessage": "fix: correct typo in README",
  "pushed": true
}
```

---

### Get Last Commit Message

```
GET /api/repos/:id/last-commit
```

Returns the subject line of the most recent commit.

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID |

**Response** `200 OK`

```json
{ "message": "feat: add user authentication" }
```

---

### Get PR Status

```
GET /api/repos/:id/pr
```

Returns GitHub pull request information for the repo's current branch, or for a specific branch when the `branch` query parameter is supplied (used to surface PRs for linked worktrees).

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID |

**Query parameters:**

| Parameter | Description |
|-----------|-------------|
| `branch` | Optional. Look up the PR for this branch instead of the repo's current branch. |

**Response** `200 OK` (PR exists)

```json
{
  "pr": {
    "number": 42,
    "title": "feat: add user auth",
    "state": "OPEN",
    "url": "https://github.com/user/repo/pull/42",
    "reviewDecision": "APPROVED",
    "checkStatus": "pass",
    "headBranch": "feature-auth",
    "isDraft": false,
    "createdAt": "2026-03-30T10:00:00Z",
    "additions": 42,
    "deletions": 18,
    "baseBranch": "main"
  }
}
```

**Response** `200 OK` (no PR)

```json
{ "pr": null }
```

| Field | Type | Description |
|-------|------|-------------|
| `number` | int | PR number |
| `title` | string | PR title |
| `state` | string | `OPEN`, `CLOSED`, or `MERGED` |
| `url` | string | URL to the PR on GitHub |
| `reviewDecision` | string | `APPROVED`, `CHANGES_REQUESTED`, `REVIEW_REQUIRED`, or empty |
| `checkStatus` | string | `pass`, `fail`, `pending`, or empty |
| `headBranch` | string | The PR's head branch name |
| `isDraft` | bool | Whether the PR is a draft |
| `createdAt` | string | ISO 8601 timestamp of when the PR was created |
| `additions` | int | Number of lines added |
| `deletions` | int | Number of lines removed |
| `baseBranch` | string | The base branch the PR targets (e.g., `main`) |

**Response** `503 Service Unavailable` — if `gh` CLI is not found.

---

### Open Terminal

```
POST /api/repos/:id/terminal
```

Opens a window of the configured [terminal emulator](../configuration/#terminal_emulator) in the repository directory, or in one of its worktrees. Zellij is not used.

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID |

**Request body** (optional):

```json
{ "path": "/home/user/Git/my-project-feature" }
```

| Field | Type | Description |
|-------|------|-------------|
| `path` | string | A worktree of this repository, as `GET /api/repos/:id/worktrees` lists it. Omit it, or send no body, to open the repository itself |

`path` is only compared with the repository's own worktree list, and the terminal opens in the matching entry as git spells it. The comparison ignores a trailing slash and `.` or `..` elements; a relative path, a path through a symlink, a subdirectory of a worktree and any other directory match nothing.

**Response** `200 OK`

```json
{ "method": "terminal-emulator", "terminal": "ghostty" }
```

**Response** `400 Bad Request` — The body is not valid JSON.

**Response** `404 Not Found` — The repository is unknown, or `path` is not one of its worktrees.

**Response** `409 Conflict` — The worktree's directory no longer exists.

`terminal` is the emulator whose window was opened.

**Response** `500 Internal Server Error` — The emulator was not found, or it failed to start.

---

### Docs Server

Arcanum can run `hugo serve` for one repository at a time. A repository qualifies when it has a `docs/` directory holding a Hugo config (`hugo.*`, `config.*` or `config/_default`); such repositories report `hasDocs: true`. Hugo runs as a child of `arc`, bound to `127.0.0.1`, and stops when `arc` stops.

```
GET    /api/docs             # current state
POST   /api/repos/:id/docs   # start for a repository (stops any other first)
DELETE /api/docs             # stop
```

**Response** `200 OK`

```json
{ "status": "running", "repoId": "home-user-git-site", "repoName": "site", "url": "http://localhost:1313/" }
```

| Field | Description |
|-------|-------------|
| `status` | `stopped`, `starting`, `running` or `failed` |
| `repoId`, `repoName` | The repository being served |
| `url` | The address Hugo reported, once running |
| `error` | Hugo's last output line, when `failed` |

`POST` returns `404` for an unknown repository and `400` when the repository has no Hugo docs.

---

### Golem Stats

```
GET /api/repos/:id/golem-stats?days=30
```

The golem stats saved on this machine for a repository. `days` is the window; `0` covers everything, and a missing or invalid value means 30.

Arcanum runs `gol stats --json` in the repository, with a 10 second limit. When `gol` or its `stats` plugin is missing or too old, it summarises the runs in golem's `stats/` directory itself, and the response has no `golem` object and no `group`, `tier`, `tiers`, `icon` or `earnedAt` on the achievements.

**Response** `200 OK`

```json
{
  "available": true,
  "summary": {
    "days": 30, "runs": 28, "passRate": 85, "totalSeconds": 370,
    "typicalCommand": "build", "typicalSeconds": 21.6,
    "latest": [{ "at": "2026-12-24T10:00:00Z", "seconds": 21.6, "passed": true }],
    "longestSeconds": 28.2, "latestFailed": 1,
    "slowest": [{ "name": "Generate SBOM", "seconds": 10.4 }],
    "failsMost": [{ "name": "Build", "count": 4 }],
    "achievements": [{
      "id": "ten-in-a-row", "title": "Ten in a row", "description": "ten passing runs without a failure",
      "earned": true, "progress": 0.2, "detail": "best 10",
      "group": "runs", "tier": "bronze", "tiers": ["bronze", "silver", "gold"], "icon": "<svg ...>",
      "earnedAt": "2026-12-20T10:30:00Z"
    }]
  },
  "golem": { "runs": {}, "reliability": {}, "timing": {}, "security": {} }
}
```

The sections of `golem` are those `gol stats --json` prints; the README of the [stats plugin](https://github.com/duplicateguid/golem-plugins/tree/main/projects/golem-stats#json) describes them.

`earnedAt` is when an earned achievement got the tier it now has, in RFC 3339 and UTC, as the plugin said it (`golem-stats` 1.4.0 or later). It is omitted when the achievement is not earned or the time is unknown; Arcanum never works one out.

`available` is `false` when golem has saved nothing for the repository.

---

### Repository Card Labels

The label shown on a repository's Tarot card. `custom` is typed by the user and `suggested` is written by the AI CLI; which one a card shows is decided in the dashboard (see `appearance.label_*`).

```
GET /api/repo-labels
```

Returns the stored labels of tracked repositories, keyed by repository ID. Repositories with no stored label are absent.

```json
{ "arcanum-a1b2c3": { "custom": "the watcher", "suggested": "The Builder" } }
```

```
PUT /api/repos/:id/label
```

Sets or clears parts of a label. A field that is absent is left alone; an empty string clears it. Labels are trimmed and cut to 40 characters. Returns the stored label.

```json
{ "custom": "the watcher" }
```

```
POST /api/repos/:id/label/suggest
```

Runs the configured AI CLI once, without tools, to suggest a label from the repository's name, top-level file names and README excerpt, stores it as `suggested` and returns the label. Responds `502` with the reason when the CLI fails or its reply is not one to five plain words; the stored label is then unchanged. Can take up to 90 seconds.

---

### Usage Stats

Arcanum keeps a local record of which features are used, which errors occur and how cantrip runs fare, in `stats.json` in its config directory. Nothing is sent anywhere.

```
GET    /api/stats?days=14    # the record; days (1-90) sizes the per-day totals
POST   /api/stats/events     # record one event
DELETE /api/stats            # forget everything
```

`POST` body: `{ "kind": "feature", "name": "Repositories view" }` or `{ "kind": "error", "source": "API", "message": "..." }`. Returns `204`, or `400` for an unknown or incomplete event.

**Response** `200 OK` (`GET`)

```json
{
  "since": "2026-12-10T08:00:00Z",
  "features": [{ "name": "Repositories view", "count": 412, "last": "2026-12-24T12:00:00Z" }],
  "errors": [{ "source": "API", "message": "POST /prs/merge: unauthorized", "count": 12, "last": "2026-12-24T11:56:00Z" }],
  "cantrips": [{ "name": "fetch-all", "runs": 21, "failed": 9, "medianMs": 8200, "last": "2026-12-24T09:00:00Z" }],
  "days": [{ "date": "2026-12-24", "count": 70 }]
}
```

---

### Sync Repository

```
POST /api/repos/:id/sync
```

Smart-sync a single repository. Behaviour depends on the current branch:

- **Default branch** (main/master/release/*): fetch with prune and fast-forward.
- **Task branch with merged PR** (remote branch pruned): checkout default branch, delete stale local branch, fast-forward.
- **Task branch with active remote**: first rebase onto `origin/<branch>` if collaborators pushed to it (conflict, or a local commit that would be dropped → `skipped`, nothing pushed; a remote tip this clone itself pushed is treated as a local rewrite and exempt; a remote commit with the same author and author date as a local-only commit is detected as a rewrite and also skipped), then rebase onto default and push with `--force-with-lease` pinned to the fetched remote SHA. Nothing is pushed if the branch already matches the remote.

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID |

**Response** `200 OK`

```json
{
  "result": {
    "status": "synced",
    "detail": "rebased onto origin/main"
  },
  "repo": {
    "id": "home-user-Git-my-project",
    "name": "my-project",
    "branch": "main",
    "status": "clean"
  }
}
```

| `status` values | Description |
|-----------------|-------------|
| `synced` | Fast-forwarded default branch, or rebased and pushed task branch |
| `cleaned` | Merged branch detected — checked out default branch and deleted stale local branch |
| `skipped` | Skipped due to safety checks (detail explains why) |
| `failed` | Operation failed (detail explains why, rebase auto-aborted if applicable) |

---

### Sync All Repositories

```
POST /api/sync
```

Smart-sync all tracked repositories sequentially. Repositories excluded from auto-sync (`auto_sync_excluded_repos`) are reported as `skipped`. A per-repo failure is returned in that entry's `error`.

**Response** `200 OK`

```json
[
  {
    "repoId": "home-user-Git-my-project",
    "name": "my-project",
    "result": { "status": "synced", "detail": "fast-forwarded main" }
  },
  {
    "repoId": "home-user-Git-my-feature",
    "name": "my-feature",
    "result": { "status": "cleaned", "detail": "merged branch feature/fix removed, now on main" }
  },
  {
    "repoId": "home-user-Git-my-lib",
    "name": "my-lib",
    "result": { "status": "skipped", "detail": "no upstream branch" }
  }
]
```

---

### Post-Sync

```
POST /api/post-sync
```

Body `{ "updatedRepoIds": ["..."] }`. Starts ecosystem detection and security scans for those repositories in the background and returns `202` with `{ "status": "accepted" }`.

---

### Scan Directory

```
POST /api/scan
```

Recursively discover git repos and add them to the tracked list.

**Request body** (optional):

```json
{ "path": "~/Git" }
```

- With `path`: scans that directory and registers it as a scan root. A leading `~` is expanded to the daemon user's home directory. A path that does not exist or is not a directory is rejected with `400` and is **not** registered.
- Without a body (or with an empty `path`): rescans every registered scan root. Roots that no longer exist are skipped and listed in `missing`; repos tracked under a skipped root are left alone rather than pruned.

**Response** `200 OK`

```json
{
  "found": 25,
  "added": 3,
  "removed": 1,
  "repos": [
    "/home/user/Git/project-alpha",
    "/home/user/Git/project-beta"
  ],
  "missing": []
}
```

| Field | Type | Description |
|-------|------|-------------|
| `found` | int | Total repos discovered under the path |
| `added` | int | New repos added (not previously tracked) |
| `removed` | int | Stale repos removed (no longer found under scan roots) |
| `repos` | string[] | List of all discovered repo paths |
| `missing` | string[] | Registered scan roots that do not exist and were skipped |

**Response** `400 Bad Request` — the requested path does not exist, no scan roots are configured, or none of the configured scan roots exist.

```json
{ "error": "scan path does not exist or is not a directory: /home/Git/typo" }
```

---

### Get Config

```
GET /api/config
```

Returns the current configuration.

**Response** `200 OK`

```json
{
  "repos": [{ "path": "/home/user/Git/my-project", "ecosystems": ["go"] }],
  "scan_roots": ["/home/user/Git"],
  "pinned_repos": ["home-user-Git-my-project"],
  "auto_sync_excluded_repos": [],
  "server_port": 8420,
  "refresh_interval": 30,
  "terminal_emulator": "ghostty",
  "pr_display": {
    "review_decision": true,
    "ci_status": true,
    "diff_stats": true,
    "age": true,
    "target_branch": true,
    "draft": true
  },
  "pr_layout": "current",
  "appearance": {
    "ui_font": "inter",
    "ui_font_size": 16,
    "code_font": "jetbrains-mono",
    "code_font_size": 13,
    "terminal_font": "jetbrains-mono",
    "terminal_font_size": 13,
    "sidebar_icon_size": "small",
    "workspace_width": "comfortable",
    "density": "comfortable",
    "show_version": true,
    "skin": "tarot",
    "card_style": "",
    "card_font": "im-fell",
    "card_font_size": 18,
    "label_custom": true,
    "label_ai": true,
    "label_state": true,
    "background_glyphs": "auto"
  },
  "agent_cli": "claude",
  "claude": {
    "model": "default"
  },
  "copilot": {
    "model": "claude-opus-5"
  }
}
```

The response holds the whole configuration; the example is abridged. See [Configuration](../configuration/) for every key.

---

### Update Config

```
PUT /api/config
```

Update configuration fields. Only provided fields are updated; omitted fields are left unchanged. `repos` entries may be given as path strings or objects.

Accepted keys: `repos`, `scan_roots`, `pinned_repos`, `auto_sync_excluded_repos`, `server_port`, `terminal_emulator`, `theme`, `refresh_interval`, `max_session_size_mb`, `cluster_poll_interval`, `pr_cache_ttl_minutes`, `pr_expanded_view`, `pr_layout`, `pr_display`, `auto_update`, `appearance`, `agent_cli`, `claude`, `copilot`. `pr_display` and `appearance` are replaced as a whole, so send every field. A `max_session_size_mb` of `0` disables session persistence (a negative value is stored as `0`), and the change applies without a restart. Other keys are ignored; notification preferences have [their own endpoint](#notifications).

**Request body:**

```json
{
  "server_port": 9090,
  "refresh_interval": 15,
  "terminal_emulator": "kitty",
  "scan_roots": ["/home/user/Git"],
  "repos": ["/home/user/Git/my-project"],
  "pinned_repos": ["home-user-Git-my-project"],
  "pr_display": {
    "review_decision": true,
    "ci_status": true,
    "diff_stats": true,
    "age": false,
    "target_branch": false,
    "draft": true
  },
  "pr_layout": "c",
  "appearance": {
    "ui_font": "inter",
    "ui_font_size": 15,
    "code_font": "fira-code",
    "code_font_size": 14,
    "terminal_font": "cascadia-code",
    "terminal_font_size": 14,
    "sidebar_icon_size": "large",
    "workspace_width": "wide",
    "density": "compact",
    "show_version": false,
    "skin": "ledger"
  },
  "agent_cli": "claude",
  "claude": {
    "model": "default"
  },
  "copilot": {
    "model": "claude-opus-5"
  }
}
```

`appearance.skin` is the id of the overall look of the dashboard, which has `ledger` and `tarot`. The server checks only the shape of the id (`^[a-z][a-z0-9-]{0,31}$`), and for one the dashboard does not know it draws the default skin, or the one matching `card_style` when that is set. It replaces `appearance.card_style`, which is still accepted and is reported as `""` unless the config or the last update set it. An update settles the skin in this order:

1. A well-formed `skin` in the request is stored as given, whatever `card_style` says. A malformed value is stored as `tarot`, or follows `card_style` when the request has one.
2. Without `skin`, `card_style` decides: `tarot` gives the Tarot skin and any other value gives Ledger.
3. With neither, the stored skin is kept.

`agent_cli` selects the AI coding CLI arcanum drives for agent workflows: `claude` (default) or `copilot`; any other value is normalised to `claude`. `claude.model` is passed to `claude --model` (`default` passes no flag); an empty or unsafe value resets it to `default`.

`copilot.model` is the model arcanum passes to `copilot --model` when it drives the Copilot CLI. It is validated against `^[A-Za-z0-9][A-Za-z0-9._-]*$` — the leading character must be alphanumeric so the id can never be mistaken for a command-line option; an empty or unsafe value resets it to the default (`claude-opus-5`).

**Response** `200 OK` — Returns the full updated config.

**Response** `400 Bad Request` — the body is not valid JSON; `error` carries the parser's message.

---

### List Copilot Models

```
GET /api/copilot/models
```

Returns the AI models the installed Copilot CLI can actually use, discovered at runtime and cached for an hour. Used by **Settings → General → Copilot Model** to populate the model picker, which is only shown (and this endpoint only called) while `agent_cli` is `copilot`.

Discovery speaks the [Agent Client Protocol](https://agentclientprotocol.com) to the CLI (`copilot --acp`) and reads the `availableModels` it reports, which is the same list the CLI's own `/model` picker offers. `copilot help config` is deliberately *not* used: it documents every identifier the CLI recognises, including many the signed-in account has no access to.

**Response** `200 OK`

```json
{
  "models": [
    { "id": "auto", "name": "Auto" },
    { "id": "claude-sonnet-5", "name": "Claude Sonnet 5" },
    { "id": "claude-opus-5", "name": "Claude Opus 5" },
    { "id": "gpt-5.6-sol", "name": "GPT-5.6 Sol" }
  ],
  "configured": "claude-opus-4.6",
  "resolved": "claude-opus-5",
  "corrected": true,
  "source": "cli"
}
```

| Field | Description |
|-------|-------------|
| `models` | The model catalogue exactly as its source reported it, in that source's order. Nothing is added, removed or reordered, so an `auto` entry is present only if the source lists one, and is not necessarily first. When `source` is `fallback` the entries are a best-effort built-in list and are not guaranteed to be accepted by the signed-in account. |
| `configured` | The model currently saved in `config.yaml`. |
| `resolved` | The model that will actually be used. |
| `corrected` | `true` when the configured model has been retired and was auto-upgraded to `resolved`. Only an authoritative catalogue can correct, so this is always `false` when `source` is `stale` or `fallback`. |
| `source` | Where the catalogue came from: `cli`, `stale` or `fallback` (see below). |

`source` reports how far the catalogue can be trusted:

| Value | Meaning |
|-------|---------|
| `cli` | A live, authoritative answer from the Copilot CLI (including one served from a cache entry that has not yet expired). |
| `stale` | Real models from an expired cache, served for display because the refresh from the CLI failed. Not authoritative: a model added since it was cached would look retired. |
| `fallback` | The built-in catalogue, used when discovery failed and nothing had ever been discovered. |

Only `cli` is authoritative. A `stale` or `fallback` catalogue is displayed but never rewrites `copilot.model` in `config.yaml`, so a failed discovery cannot change what a user configured.

---

### Get Refresh Status

```
GET /api/refresh-status
```

Returns the current state of the auto-refresh scheduler.

**Response** `200 OK`

```json
{
  "enabled": true,
  "interval": 30,
  "running": false,
  "lastRefreshed": "2026-04-03T12:00:00Z",
  "lastResult": {
    "totalRepos": 10,
    "totalUpdated": 2,
    "totalUpToDate": 7,
    "totalSkipped": 0,
    "totalNoUpstream": 1,
    "totalErrors": 0,
    "finishedAt": "2026-04-03T12:00:05Z"
  }
}
```

| Field | Type | Description |
|-------|------|-------------|
| `enabled` | bool | Whether auto-refresh is active (refresh_interval > 0) |
| `interval` | int | Refresh interval in minutes |
| `running` | bool | Whether a refresh is currently in progress |
| `lastRefreshed` | string | ISO 8601 timestamp of last refresh (omitted if never) |
| `lastResult` | object | Summary from last refresh (omitted if never) |

---

### Trigger Refresh

```
POST /api/refresh
```

Smart-sync every tracked repository on demand (the same per-repository logic as [Sync Repository](#sync-repository), skipping those excluded from auto-sync), then record the outcome as the last refresh result.

**Response** `200 OK` — one entry per repository, shaped like [Sync All Repositories](#sync-all-repositories).

**Response** `400 Bad Request` — `{ "error": "no repos tracked" }`.

---

### Get Repo Session

```
GET /api/repos/:id/session
```

Returns the persisted session history for a repository. Includes terminal and golem command entries with output, exit codes, and timing.

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID |

**Response** `200 OK`

```json
{
  "repo_id": "home-user-Git-project",
  "entries": [
    {
      "id": "a1b2c3d4",
      "timestamp": "2026-04-05T12:00:00Z",
      "tab": "terminal",
      "command": "git status",
      "output": [{ "text": "On branch main", "stream": "stdout" }],
      "exit_code": 0,
      "duration": "0.2s",
      "source": "manual"
    }
  ],
  "updated_at": "2026-04-05T12:00:00Z"
}
```

Entries with `"trimmed": true` have had their output removed by size-based compaction — only metadata remains.

---

### Delete Repo Session

```
DELETE /api/repos/:id/session
```

Clears all persisted session history for a repository.

**Path parameters:**

| Parameter | Description |
|-----------|-------------|
| `id` | Repository ID |

**Response** `200 OK`: `{ "status": "ok" }`

---

### Get Recent Session Entries

```
GET /api/repos/:id/session/recent?n=10
```

The last `n` entries (default 10) of the same record.

---

### List Golem Clusters

```
GET /api/golem/clusters
```

Returns the clusters in Golem's `config.yaml`, the active one, and whether it agrees with the kubectl current-context. See the [Cluster Aspect]({{< relref "/docs/plugins/cluster-aspect" >}}) for where the file is looked up.

**Response** `200 OK`

```json
{
  "active": "staging",
  "clusters": [
    {
      "name": "staging",
      "kubeContext": "staging-admin@kubernetes",
      "registries": ["registry.example.com"]
    }
  ],
  "status": {
    "state": "drifted",
    "currentContext": "dev-admin@kubernetes",
    "expectedContext": "staging-admin@kubernetes",
    "remedy": "run: gol cluster switch staging (or: kubectl config use-context staging-admin@kubernetes)"
  }
}
```

`clusters` is sorted by name and `registries` is always an array. `status` comes from `gol cluster status --json` (the `cluster` golem plugin: `gol plugin install cluster`), bounded to 8 seconds:

| `state` | Meaning |
|---------|---------|
| `aligned` | The kubectl current-context is the active cluster's kube-context |
| `drifted` | The kubectl current-context is a different context |
| `unknown` | The current-context could not be determined |
| `not-applicable` | The active cluster has no kube-context to compare |
| `no-active-cluster` | No `active-cluster` is set |
| `unavailable` | The command could not run or printed no usable JSON, for example because the `cluster` plugin is not installed; the other `status` fields are empty |

**Response** `500 Internal Server Error` when `config.yaml` is not found or cannot be parsed.

---

### Version and Update

```
GET  /api/version                 # { "version": "..." } (no token needed)
GET  /api/version/changelog?tag=  # { "body": "<release notes>" }; tag defaults to the running version
POST /api/update                  # { "status": "updated" | "up_to_date", "version": "..." }
GET  /api/health                  # { "status": "ok" } (no token needed)
```

After `POST /api/update` answers `updated`, a daemon running as the systemd service sends a `system.update` notification, waits 5 seconds and restarts on the new binary. Until then `/api/version` still reports the old version.

---

### Pull Requests Across Repositories

```
GET /api/prs?refresh=true
```

Returns `{ "prs": [...], "trackedRepos": ["owner/repo"] }`: the open pull requests where you are reviewer, assignee or author. Each has the fields of [Get PR Status](#get-pr-status) plus `repoFullName`, `author`, `labels`, `role` (`reviewer`, `assignee` or `author`), `bodySnippet` and `isTracked`. Results are cached for `pr_cache_ttl_minutes`; a stale cache is returned at once and refreshed in the background, and `refresh=true` forces a fetch. `503` if `gh` is not found.

```
POST /api/prs/bulk-action
```

Body `{ "action": "auto-approve" | "auto-complete", "prs": [{ "repo": "owner/repo", "number": 42 }] }`. Returns `{ "results": [{ "repo", "number", "ok", "error" }] }`.

---

### Plugins: Runes, Aspects, Cantrips and Codex

```
GET    /api/runes                      # { "runes": [...] }
POST   /api/runes/install              # { "source", "force", "from_source", "branch" } → 201
GET    /api/runes/:name
POST   /api/runes/:name/enable
POST   /api/runes/:name/disable        # 403 for a locked rune
POST   /api/runes/:name/update
DELETE /api/runes/:name

GET    /api/aspects                    # { "aspects": [...] }
POST   /api/aspects/install            # same body as runes
GET    /api/aspects/:name
POST   /api/aspects/:name/enable
POST   /api/aspects/:name/disable      # 403 for a locked aspect
POST   /api/aspects/:name/update
DELETE /api/aspects/:name              # 403 for a bundled aspect
GET    /api/aspects/:name/bundle       # the aspect's entrypoint file
GET    /api/aspects/:name/assets/*

GET    /api/cantrips                   # object keyed by cantrip name
POST   /api/cantrips/add               # { "name", "run", "description", "scope", "group", "output", "condition", "reason", "confirm", "repos" } → 201, 409 if it exists
POST   /api/cantrips/availability      # { "repo": "<path>" } → { "availability": { "<name>": true } }
POST   /api/cantrips/:name/check       # { "repo": "<path>" } → { "available": true }
POST   /api/cantrips/:name/run         # { "repo": "<path>" } → { "results": [...] }; repo may be omitted when scope is "all"
DELETE /api/cantrips/:name             # 403 for a core cantrip

GET    /api/codex                      # the registry index
GET    /api/codex/search?q=            # { "results": [...] }
POST   /api/codex/refresh              # { "status", "runes", "aspects", "cantrips" }
```

---

### Run a Command

```
POST /api/command/run
```

Body `{ "command": "git status", "repo": "/home/user/Git/my-project", "tab": "terminal", "source": "manual" }`; `command` and `repo` are required. The command must start with `arc `, `git `, `gol `, `kubectl ` or `helm ` and may not contain newlines or shell chaining and substitution characters, otherwise `403`. Too many concurrent commands give `429`. The response is a server-sent event stream: `output` (`line`, `stream`), then `done` (`exitCode`, `duration`), or `error` (`message`). The run is saved to the repository's session.

---

### Security Scanning

```
GET    /api/repos/:id/security              # last scan result; 404 if none
GET    /api/repos/:id/security/status       # { "status", "repoId" }
POST   /api/repos/:id/security/scan         # { "rebuild": true } (optional, default true)
POST   /api/repos/:id/security/fix          # { "cves": [], "resume": false, "restart": false }
POST   /api/repos/:id/security/fix/cancel   # { "status": "cancelled" | "no_active_fix" }
GET    /api/repos/:id/security/fix/status   # server-sent events: output, step, done
GET    /api/repos/:id/security/fix/state    # the live or saved fix job
DELETE /api/repos/:id/security/fix-state    # remove the saved state and its worktree
```

Scan status is `idle`, `building`, `scanning`, `complete` or `failed`. An empty `cves` list fixes every finding of the last scan.

A fix works in the worktree `<repo>-security-fix`, next to the repository. It fails with an error, and leaves the path untouched, if something is already there that is not Arcanum's own fix worktree.

---

### Cluster Health

These run `kubectl` and `helm` against the kube-context of golem's active cluster.

```
GET /api/cluster/health           # { "available", "error", "nodes", "pods" }
GET /api/cluster/pods/problems    # { "available", "pods" }
GET /api/cluster/nodes/resources  # { "available", "nodes" }
GET /api/cluster/events           # { "available", "events" } (warnings only)
GET /api/cluster/charts           # { "charts" } found in tracked repositories
GET /api/cluster/helm/releases    # { "available", "releases" }
GET /api/cluster/deploys/drift    # { "available", "drifts" }: deployed against source versions
```

Source versions are resolved with `gol repo-version`, falling back to `Chart.yaml`.

---

### Notifications

```
GET    /api/notifications?category=&type=&read=&limit=50&offset=0  # { "notifications", "total", "unreadCount" }
GET    /api/notifications/unread-count   # { "count" }
POST   /api/notifications/read           # { "ids": [] } → 204
POST   /api/notifications/read-all       # 204
DELETE /api/notifications                # { "ids": [] } → 204
GET    /api/notifications/preferences
PUT    /api/notifications/preferences    # returns the normalised preferences
GET    /api/notifications/metadata       # categories, digest windows, severities
POST   /api/notifications/test           # { "category" } → { "delivered", "desktop", "digested" }
```

Categories are `refresh`, `security`, `command` and `system`.

`session_waiting` is sent once each time an [agent session](#familiars) starts waiting for you, in the `system` category, with the session's id in `metadata.sessionId`. It is never held for a digest. `familiar_changed` is a silent signal that sessions or worktree states changed; it is pushed over the WebSocket and never stored.

---

### WebSockets

These sit outside `/api` and take the token as `?token=`.

| Path | Description |
|------|-------------|
| `/ws/terminal?repo=<path>` | A shell in a tracked repository |
| `/ws/notifications` | Live notifications |

---

## Error Handling

All error responses follow a consistent format:

```json
{ "error": "description of the problem" }
```

| Status | Meaning |
|--------|---------|
| `200`, `201`, `202`, `204` | Success |
| `400` | Bad request (missing or invalid input) |
| `401` | Missing or wrong auth token |
| `403` | Not allowed (command, locked or bundled plugin, core cantrip, WebSocket `Origin`) |
| `404` | Repository or other resource not found |
| `409` | Already exists |
| `421` | The `Host` header does not name this daemon |
| `429` | Too many concurrent commands |
| `500` | Internal error (git command failed, config save failed) |
| `502` | The AI CLI failed to suggest a label |
| `503` | Service unavailable (required tool like `gh` not found) |

## CORS

The frontend is embedded in the same binary and served from the same origin. CORS headers are sent only to origins listed in `allowed_origins`, and to the origin named by the `ARCANUM_DEV_ORIGIN` environment variable when the daemon was started with it (for example `http://localhost:5173`, the Vite dev server). A listed origin can read the auth token and open a terminal.

## Host and Origin Checks

Every request's `Host` header must be `localhost`, a loopback IP address, `arcanum` (see below), the configured `listen_address` (any IP address when it is a wildcard) or the host of an `allowed_origins` entry. Ports are ignored. Other hosts get `421`.

The bare host `arcanum` is accepted over TLS. Over plain HTTP it is accepted only when `/etc/hosts` contains `127.0.0.1 arcanum` (read at startup) and the daemon is not running under WSL; otherwise list the origin with its port, such as `http://arcanum:8420`, in `allowed_origins`.

WebSocket endpoints accept a request with no `Origin` header, a same-origin request (the scheme included, so a TLS-terminating proxy in front of a plain-HTTP daemon must be listed in `allowed_origins`), and requests from `allowed_origins` or the development origin. Other origins get `403`.
