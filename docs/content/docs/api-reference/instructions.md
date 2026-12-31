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
  "userPartial": false,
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
    "tokens": { "claude": 1024, "copilot": 1024 },
    "partial": false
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
| `alwaysLoadedTokens` | For each tool, about how many tokens your own, user-level files start a session with, their imports included wherever those are, a file reached by two names counted once. The `weight` finding and the tab's headline use it |
| `files[].repoId` | The repository whose directory the file's path is in; empty for any other file, which counts as yours |
| `files[].loads` | `always`, `paths` (for files that match `patterns`), `import` (another file imports it; with no `tools`, only files of other repositories or of yours do) or `local` (`CLAUDE.local.md`) |
| `files[].linkTarget` | The file an edit changes, when this one is a symbolic link, with `~` for the home directory; otherwise empty |
| `repos[].fileIds` | The files in the repository that its own instruction files are or import. A file that it imports from elsewhere is not among them, and neither is one that only others import |
| `repos[].sessions30d` | Claude Code transcripts changed in the last 30 days. They are counted, not opened |
| `repos[].tokens` | About how much a session there starts with, your own files and imports from elsewhere included, a file reached by two names counted once |
| `repos[].partial` | The repository was not looked through in full: it reached a [limit](#limits), or the report ran out of time. It may have files and findings that are not listed |
| `userPartial` | The same for your own, user-level files. `alwaysLoadedTokens` and every `repos[].tokens` may then be too low |
| `findings[].kind` | `missing`, `wrong_tool`, `broken`, `drift`, `weight` or `risk` |
| `findings[].fileId`, `findings[].repoId` | What the finding is about; either can be empty |

Tokens are an estimate: the bytes divided by four. A repository whose directory is gone is left out.

A file belongs to the repository that its path is in, or to you. Links do not change that: a rule in `~/.claude/rules` that links into a repository is yours, and a `CLAUDE.md` that links to a file of yours is the repository's. A file with two such names is listed under each.

Only the owner decides what the report says of a file: which tools read it, how it loads, its imports and its findings. A repository that imports a file of another one, or of yours, follows it for its own sessions and rules, and changes nothing about it. If the owner does not use the file itself, it is listed under the owner as `import`, with no `tools`, and only the Risk rule looks at it: a credential there is reported for whoever imports the file.

An imported file's own imports are read with no more rights than its importer had, and with no more than the repository that holds it gives its own files. Each repository further down a chain adds its limit, so a chain cannot reach a file that one of the repositories on it could not.

### Limits

A repository's files decide how much work a report takes, so every part of that work is bounded. The limits apply to your own files and to each repository separately: one repository takes nothing from another.

| Limit | Value |
|---|---|
| Files listed | 5,000 |
| Directories of a repository looked in | 20,000, and 100,000 entries of one directory |
| Entries of the rules directories looked at | 10,000, to a depth of 8 |
| Imports followed | 1,000 |
| Files of other owners | A quarter of the two limits above on files and imports; they are followed last, after everything the repository or you hold |
| Repositories whose links one path or chain of imports goes through | 8; nothing is followed or served past them |
| File read for imports, task names and comparison | 256 KB; a line or an HTML comment that the limit cuts is not judged, and a file whose imports are cut leaves its repository partial |
| Frontmatter read | 16 KB, and the first 100 patterns of a file; a pattern over 1 KB is left out |
| Taskfile read | 128 KB, with those it includes to a depth of 5, and 32 other namespaces of an include |
| Files and directories listed to check globs | 100,000, to a depth of 128 |
| Findings of one rule | 50 for a file and 500 in all; a name that a finding quotes is cut at 160 bytes |

A pattern with more than 15 wildcards and alternatives together is not checked. Matching a pattern against a path is paid for by the steps it takes, so a pattern that is slow to match uses up the budget below sooner and costs no more time than that.

No path longer than 1,024 bytes is looked at: not a file or directory that deep, and not an import, an include or a link's target that long. A repository that has one is partial.

The work itself has a budget, counted in units: every file-system call, every directory entry, every byte read, parsed or searched, and every byte kept for the report costs some. Listing the files has a budget of about 16 million units. Each of the Broken, Drift and Risk rules, which read the files, then has a budget of its own, of 4 to 32 million units, so that a repository that uses up what one rule may spend loses no finding of another.

A budget is also a limit on time. The rates are set so that a unit takes well under 100 nanoseconds, but nothing depends on their being right: each budget is given 100 nanoseconds a unit on the clock, from its first unit, and ends when that time is over even if units are left. So listing a repository's files takes 1.7 seconds at most, and the listing and all the rules about 7 seconds, whatever the repository holds. The clock is looked at between steps of the work; it does not interrupt a single file-system call that hangs, on a network mount for instance.

A repository that reaches a limit, uses up a budget or runs out of its time is listed as far as it got, and has `partial` set. The files found until then are complete and the rest are missing. It is not reported as having no instruction file, the Wrong Tool and Drift rules say nothing about it, and a rule that could not finish reports what it found until then and nothing about the rest. The server's log names it as well, and your own files when `userPartial` is set.

The whole report has one minute. When that is over, what is finished is returned: the repositories that were not reached are listed with no files and `partial` set, and no rule runs on them. Such a report is kept like any other, until the next scan or refresh. One repository cannot use up the minute, but about nine that each take all of their time can: the ones after them are then partial, not reported wrongly.

Frontmatter and Taskfiles are YAML from the repository. Frontmatter that names `paths` or `applyTo` twice, or does not parse, is not used at all: the file is listed as loading always. Frontmatter that is over its limit, merges mappings with `<<`, or has a pattern too long to keep may scope the file to paths that were not read: a rule with such frontmatter is listed as loading by path, not always, and is not counted in what a session starts with. A Taskfile is read only when it is inside the repository and outside `.git`; one that is too large, does not parse, merges mappings with `<<`, or is included from elsewhere may define any task, so no task is reported as undefined against it. The namespace of an include on its own, as in `task docs`, is never reported. A Taskfile or a Makefile that is a link out of the repository counts as being there, whatever the link leads to.

The Drift rule says nothing about a repository when one of the files it compares is over 256 KB.

A glob is checked against the repository's files, except those under `.git`, `node_modules` and `.claude/worktrees`: a glob that names one of those directories is not checked, and one that could match inside a `node_modules` or `.claude/worktrees` directory that is there, such as `**/*.ts` beside `node_modules`, is not reported. [Claude Code](https://code.claude.com/docs/en/memory#path-specific-rules) and [GitHub Copilot](https://docs.github.com/en/copilot/how-tos/configure-custom-instructions/add-repository-instructions) each document how they match `paths` and `applyTo`. The check reads `*` as staying within one directory, as Copilot does; Claude Code documents that a pattern such as `*.md` matches at any depth, so one reported for a Claude rule may still load it. Braces without a comma, as in `app/{id}`, are read as themselves, which neither documents. `[...]` is one of a set of characters, as Claude Code documents; so that a directory such as `[slug]` is not called missing, a glob is also not reported when a directory or a file is named like the part of it that has the brackets. Neither is a glob checked that uses syntax the check does not read as every tool does: a backslash, a group such as `@(a|b)`, or a range such as `{1..3}`. The pattern of a file placed in a subdirectory is that directory, which is never reported. Where a repository links to a directory outside itself, the link is not followed and no glob of that repository is reported as matching nothing. A link from a repository's rules, or one a repository holds on the way to your own rules, to a directory outside the repository, your home and the tools' directories is not followed. A CI workflows directory that a link takes out of the repository is not counted as automation.

`@path` imports are not read from code blocks, fenced or indented, from code spans or from HTML comments, and a `#` part of a reference is left out of its path.

Some things about a path outside a repository do show in the report. An import or a symlink of an instruction file is listed, with its size and the time it was last changed, when its target is a file, and reported as broken when nothing is there, wherever the target is. An `@` reference to nothing counts as an import only if it is written as a path to a file (starting `~/`, `./`, `../` or `/`, with an extension) or ends in the extension of a text or configuration file (`.md`, `.markdown`, `.mdc`, `.txt`, `.json`, `.yaml`, `.yml`, `.toml`), so that a handle, a package name or a version number is not reported. So a repository can learn whether a path on this machine exists, whether it is a file, how large it is and when it changed, from a report it has no way to read: the report goes only to you. The content of a file is served only as [Read an Instruction File](#read-an-instruction-file) allows.

A report is made on the first request, after a [scan](../sync-and-scan/#scan), on a refresh, and when the tracked repositories have changed. A request waits only when there is no report for the repositories tracked now. `500` when the server is stopping before a report is made.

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
