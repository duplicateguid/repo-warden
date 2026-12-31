+++
title = "Instructions"
description = "The instruction files that Claude Code and GitHub Copilot read, and what is wrong with them."
icon = "description"
draft = false
toc = true
weight = 316
tags = ["api", "instructions", "claude", "copilot"]
+++

The instruction files are listed in the background. Requests are answered from the last report.

## List Instruction Files

```
GET /api/instructions
```

```json
{
  "checkedAt": "2026-01-10T09:00:00Z",
  "homes": {
    "claude": { "found": true, "dir": "~/.claude" },
    "copilot": { "found": false, "dir": "~/.copilot" }
  },
  "alwaysLoadedTokens": { "claude": 2048, "copilot": 0 },
  "files": [{
    "id": "5f2b0c9a1d3e4f60718293a4b5c6d7e8",
    "tools": ["claude", "copilot"],
    "repoId": "home-user-Git-my-project",
    "name": "CLAUDE.md", "dir": "~/Git/my-project",
    "loads": "always", "patterns": [],
    "bytes": 4096, "tokens": 1024, "modifiedAt": "2026-01-09T12:00:00Z",
    "linkTarget": ""
  }],
  "repos": [{
    "repoId": "home-user-Git-my-project",
    "fileIds": ["5f2b0c9a1d3e4f60718293a4b5c6d7e8"],
    "sessions30d": 12,
    "tokens": { "claude": 1024, "copilot": 1024 }
  }],
  "findings": [{
    "id": "...", "kind": "broken",
    "fileId": "5f2b0c9a1d3e4f60718293a4b5c6d7e8", "repoId": "home-user-Git-my-project",
    "text": "..."
  }]
}
```

| Field | Meaning |
|-------|---------|
| `homes` | Each tool's user directory, and whether it exists |
| `alwaysLoadedTokens` | For each tool, about how many tokens of your own, user-level files start a session, a file reached by two names counted once. The `weight` finding and the tab's headline use it |
| `files[].repoId` | Empty for one of your own, user-level files |
| `files[].loads` | `always`, `paths` (for files that match `patterns`), `import` (another file imports it) or `local` (`CLAUDE.local.md`) |
| `files[].linkTarget` | The file an edit changes, when this one is a symbolic link, with `~` for the home directory; otherwise empty |
| `repos[].sessions30d` | Claude Code transcripts changed in the last 30 days. They are counted, not opened |
| `repos[].tokens` | About how much a session there starts with, your own files included |
| `findings[].kind` | `missing`, `wrong_tool`, `broken`, `drift`, `weight` or `risk` |
| `findings[].fileId`, `findings[].repoId` | What the finding is about; either can be empty |

Tokens are an estimate: the bytes divided by four. A repository whose directory is gone is left out.

An imported file's own imports are read with no more rights than its importer had, and with no more than the repository that holds it gives its own files. Each repository further down a chain adds its limit, so a chain cannot reach a file that one of the repositories on it could not.

At most 1,000 imports are followed for your own files and for each repository. Globs are checked for the first 100 patterns of a file, and not for a pattern over 1 KB or one with more than 15 wildcards and alternatives together, which would be slow to match. Where a repository links to a directory outside itself, the link is not followed and no glob of that repository is reported as matching nothing.

A link from a repository's rules, or one a repository holds on the way to your own rules, to a directory outside the repository, your home and the tools' directories is not followed, and at most 10,000 entries of one repository's rules directories are looked at. The work done for one repository, and for each tool's user files, has a budget: every file-system call, every directory entry and every byte read counts against it, a second or two's worth when the files are listed and as much again when they are checked. A repository that uses up its budget is listed as far as it got: the files found until then are complete, the rest are missing, and nothing is reported about what could not be checked. It takes nothing from the budget of another repository. A repository's file that another one imports is listed as its own repository's.

A report is made on the first request, after a [scan](../sync-and-scan/#scan), on a refresh, and when the tracked repositories have changed. A request waits only when there is no report for the repositories tracked now. `500` when the files cannot be listed, which includes a report that takes more than a minute to build.

## Refresh Instruction Files

```
POST /api/instructions/refresh
```

Looks at the files again and returns the new report. No body.

## Read an Instruction File

```
GET /api/instructions/files/:id
```

```json
{ "content": "# My project\n", "truncated": false }
```

Only an `id` of the current report is accepted, never a path. `truncated` is true for a file over 256 KB, of which the first 256 KB are sent.

| Status | Why |
|--------|-----|
| `403` | The link leads to no file, or into or through a `.git` directory, or the file is not one whose content is read. A repository's own files are read whatever their name. Anything else, your own files included, must be Markdown or text (`.md`, `.markdown`, `.mdc`, `.txt`), and a repository reaches it only in your home or the tools' directories. `~/.claude/CLAUDE.md` and Copilot's `copilot-instructions.md` count as text whatever their links lead to, but a link held by a repository, the tools' directories included, leads them to a file that is not text only inside that repository. An imported file also has to satisfy every repository on the chain of imports, and a file reached through symbolic links every repository that holds one of those links. Not counted are the links on the way to your home, the tools' directories and the repositories, those of a home that is itself a repository, and, for text, those of a tool's own directory: a link in `~/.claude/rules` may lead to text anywhere. A path through more than 40 symbolic links is not followed, as the system itself refuses it |
| `404` | No such `id` in the report |
| `409` | The file was removed, or its path leads to another file, since it was listed. Refresh the report |

## Open an Instruction File

```
POST /api/instructions/files/:id/open
```

Opens the file in the configured [editor](../../configuration/repositories-and-sync/#editor), or for a symbolic link the file it leads to. No body. The response, and the errors about the editor, are those of [Open in Editor](../repositories/#open-in-editor); a file that cannot be read is refused as above.

## Check the Setup

```
GET /api/instructions/setup
```

```json
[
  { "id": "rung", "name": "rung", "state": "present", "detail": "0.5.11", "command": "" },
  { "id": "pueue", "name": "pueue", "state": "missing", "detail": "not found", "command": "cargo install --locked pueue" }
]
```

Which of the tools that work on instruction files are installed. It is checked on each request, and nothing is installed: `command` is for you to run.

| `id` | Present when |
|------|--------------|
| `claude`, `copilot`, `rung`, `pueue` | The program is on the service's `PATH`. `detail` is its `--version`, given 5 seconds |
| `rung-skill` | `skills/rung/SKILL.md` is in the user directory of each tool that has one, Claude's when neither does |
| `playbook` | The five rules of the [agentic-dev playbook](https://github.com/duplicateguid/agentic-dev/tree/main/playbook) are in `~/.claude/rules` |
| `claude-md-management` | The plugin is in `~/.claude/plugins/installed_plugins.json` |

`CLAUDE_CONFIG_DIR` and `COPILOT_HOME` move the two user directories.
