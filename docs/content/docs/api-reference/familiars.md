+++
title = "Familiars"
description = "Live Claude Code sessions and the worktrees they are in."
icon = "pets"
draft = false
toc = true
weight = 305
tags = ["api", "familiars", "sessions", "worktrees"]
+++

A familiar is a live Claude Code session. See [Familiars](../../plugins/familiars/) for setup.

## List Familiars

```
GET /api/familiars
```

Every session and linked worktree across the tracked repositories, with all their details; there is no per-row endpoint.

```json
{
  "available": true,
  "toolFound": true,
  "rows": [{
    "id": "home-user-Git-my-project:/home/user/Git/my-project-feature",
    "state": "parked", "stateSince": "2026-01-10T09:00:00Z", "origin": "user",
    "repoId": "home-user-Git-my-project", "repoName": "my-project",
    "worktree": { "path": "/home/user/Git/my-project-feature", "branch": "feature/x" },
    "pr": { "number": 42, "url": "https://github.com/user/repo/pull/42", "state": "OPEN", "isDraft": false, "checks": "pass" },
    "nothingToLose": true,
    "cleanup": { "wouldRemove": false, "keptReason": "..." }
  }],
  "unattached": [],
  "counts": { "needs-you": 0, "active": 0, "resting": 0, "at-risk": 0, "parked": 1, "landed": 0, "orphaned": 0 },
  "sessionsCheckedAt": "2026-01-10T09:05:00Z",
  "worktreesReadAt": "2026-01-10T09:00:00Z"
}
```

| Field | Meaning |
|-------|---------|
| `available` | False without a session registry |
| `toolFound` | True when the user directory of Claude Code or Copilot exists; the dock icon is hidden without it |
| `rows` | Sessions in tracked repositories and linked worktrees without one, most urgent first |
| `unattached` | Sessions in no tracked repository; they have no `repoId`, `repoName` or `worktree` |
| `counts` | Rows and unattached per state |
| `sessionsCheckedAt`, `worktreesReadAt` | Age of the data; `worktreesReadAt` is the oldest repository read. Omitted when there is none |

Fields of a row, omitted when they do not apply:

| Field | Meaning |
|-------|---------|
| `id` | Stable across restarts. The [`row` link parameter](../../plugins/familiars/#links-to-the-page) takes it |
| `origin` | `claude-desktop`, `claude-cli`, `claude`, `user` or `unknown` |
| `session` | `id`, `name`, `cwd`, `status` (`busy`, `idle`, `waiting`), `statusSince`, `startedAt`, `origin`, `waitingFor`, `hostSessionId` |
| `worktree` | As in [List Worktrees](../worktrees/#list-worktrees) |
| `pr` | `number`, `url`, `state`, `isDraft`, `title`, `checks` (`pass`, `fail`, `pending`), `review`. Only your open pull requests are matched |
| `nothingToLose` | A parked worktree that a prune with `includeParked` would remove |
| `cleanup` | What a plain prune would do: `wouldRemove`, and `keptReason` if not |
| `parent`, `parentName` | The session that started this one: its `session.id` if listed, else its name |

While the [`familiars` aspect is off](../../plugins/familiars/#turning-familiars-off), `available` is false and the lists are empty. `500` when the sessions cannot be read at all.

## States

Most urgent first: `needs-you` (a session is waiting), `active` (busy), `resting` (idle), `at-risk` (old unpushed or uncommitted work), `parked` (also a new worktree with no commits, its `worktree.fresh` true), `landed` (merged), `orphaned` (directory or remote branch gone).

## Refresh Familiars

```
POST /api/familiars/refresh
```

Re-reads the worktrees of every repository and the session registry, without fetching. Returns `204`. `404` when the aspect is off, `500` when the registry cannot be read.

## Resume a Session

```
POST /api/familiars/:sessionId/resume
```

Runs `claude --resume` in a terminal window for a session that this daemon saw end. No body.

```json
{ "method": "terminal-emulator", "terminal": "ghostty" }
```

When no window can be opened, `method` is `clipboard` and `command` holds the command to paste.

| Status | Why |
|--------|-----|
| `400` | Malformed session ID |
| `404` | No ended session with this ID, or the aspect is off |
| `409` | Still running (`"code": "session_live"`), just resumed, owned by the desktop app, directory unknown or gone, or a path unsafe to paste |
| `503` | The sessions cannot all be read |
