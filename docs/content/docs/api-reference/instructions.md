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
  "activeTool": "claude",
  "alwaysLoadedTokens": { "claude": 2048, "copilot": 0 },
  "weightBudgetTokens": 8000,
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
    "text": "...", "tool": "claude"
  }]
}
```

| Field | Meaning |
|-------|---------|
| `homes` | Each tool's user directory, and whether it exists |
| `activeTool` | The agent Arcanum is set to use, [`agent_cli`](../api-reference/configuration/#update): `claude` or `copilot`. If that tool's user directory does not exist and the other's does, the other. Saving a change of the setting through the API reads the files again; after an edit of the configuration file, refresh |
| `alwaysLoadedTokens` | For each tool, about how many tokens your own, user-level files start a session with, their imports included wherever those are, a file reached by two names counted once. The `weight` finding and the tab's headline use it |
| `weightBudgetTokens` | The budget that `alwaysLoadedTokens` is held against for the `weight` finding: [`instructions.weight_budget_tokens`](../api-reference/configuration/#update) |
| `files[].repoId` | The innermost repository whose directory the file's path is in; empty for any other file, which counts as yours. The tools' user directories are yours even when one of them is a tracked repository |
| `files[].loads` | `always`, `paths` (for files that match `patterns`), `import` (another file imports it; with no `tools`, only files of other repositories or of yours do) or `local` (`CLAUDE.local.md`) |
| `files[].realRepoId` | The tracked repository whose checkout an edit changes, when that is another one than `repoId`: one of your own files has it when it, or the directory it is in, is a link into a repository. Otherwise absent |
| `files[].linkTarget` | The file an edit changes, when this one is a symbolic link or is reached through one, with `~` for the home directory; for a link to nothing, what it names. Otherwise empty |
| `repos[].fileIds` | The files in the repository that its own instruction files are or import. A file that it imports from elsewhere is not among them, though `tokens` counts it, and neither is one that only others import |
| `repos[].sessions30d` | Claude Code transcripts changed in the last 30 days. They are counted, not opened |
| `repos[].tokens` | About how much a session there starts with, your own files and imports from elsewhere included, a file reached by two names counted once |
| `repos[].partial` | The repository was not looked through in full: it reached one of the [limits](#limits) that set this, or the report ran out of time. It may have files and findings that are not listed |
| `userPartial` | The same for your own, user-level files. `alwaysLoadedTokens` and every `repos[].tokens` may then be too low |
| `findings[].kind` | `missing`, `wrong_tool`, `broken`, `drift`, `weight` or `risk`. [What each means](../../dashboard/instructions/#findings) |
| `findings[].fileId`, `findings[].repoId` | What the finding is about; either can be empty |
| `findings[].tool` | The only tool the finding concerns, or empty when it holds for either. `weight`: the tool whose sessions are over the budget. `wrong_tool`: `claude`. `broken` and `risk`: the tool, when only one reads the file (for a credential in a file of another owner, only one tool of the sessions that import it). Empty for `missing` and `drift`. No finding is left out because of it |

Tokens are an estimate: the bytes divided by four. A repository whose directory is gone is left out.

A file belongs to the repository that its path is in, or to you. It is the path itself that counts, with only the links on the way to a repository's root followed, and not the file that the path leads to: a rule in `~/.claude/rules` that links into a repository is yours, and a `CLAUDE.md` that links to a file of yours is the repository's. A file with two such names is listed under each. [ADR 031](../../adrs/031-per-scope-view-of-instruction-files/) has the reasons.

Only the owner decides what the report says of a file: which tools read it, how it loads, its imports and its findings. A repository that imports a file of another one, or of yours, follows it for its own sessions and rules, and changes nothing about it. Such a file is left out of the importer's `fileIds`, and is counted in its `tokens` when its sessions start with it. If the owner does not use the file itself, it is listed under the owner as `import`, with no `tools`, and only the Risk rule looks at it: a credential there is reported for whoever imports the file.

An imported file's own imports are read with no more rights than its importer had, and with no more than the repository that holds it gives its own files. Each repository further down a chain adds its limit, so a chain cannot reach a file that one of the repositories on it could not.

One consequence: `~/.claude` tracked as a repository lists none of its files, as they are yours, and can be reported as having no instruction file.

### Limits

A repository's files decide how much work a report takes, so every part of that work is bounded. The limits apply to each repository, and to each of your two user directories, separately: one repository takes nothing from another, except from the minute that the whole report has.

| Limit | Value |
|---|---|
| Files listed, imported ones included | 5,000 |
| Directories of a repository looked in | 20,000, and up to 100,000 entries of each. A CI workflows directory inside the repository with more entries than that sets `partial` |
| Entries of all its rules directories looked at | 10,000, to a depth of 8. Directories that a link leads to outside the repository have 10,000 of their own, and reaching either limit there does not set `partial` ([why](#rules-in-a-directory-outside)) |
| Imports followed | 1,000, each at most four steps from a file that is not imported, as Claude Code does. An import further down is not followed, and that does not set `partial` |
| Files of other owners | A quarter of the two limits above on files and imports; they are followed last, after everything the repository or you hold |
| Repositories that one path or chain of imports goes through, by a link or a file they hold | 8, the first one included; nothing is followed or served past them. A file that a symbolic link would take past them can be listed and not read without that setting `partial` |
| File read for imports, task names, credentials and comparison | 256 KB; a line or an HTML comment that the limit cuts is not judged |
| Frontmatter read | 16 KB, and the first 100 patterns of `paths` or `applyTo`; a pattern over 1 KB is left out |
| Taskfile read (does not set `partial`) | 128 KB, with those it includes to a depth of 5, and 32 other namespaces of an include |
| Files and directories listed to check globs | 100,000, in 128 levels of directories, the root included |
| Findings of the Broken and Risk rules, each | 50 for a file and 500 for a repository; a name that a finding quotes is cut at 160 bytes |

A pattern in which runs of `*` and commas come to more than 15 is not checked, and a task name over 128 bytes is passed over; neither sets `partial`. Matching a pattern against a path is paid for by the steps it takes, so a pattern that is slow to match uses up the budget below sooner and costs no more time than that.

No path longer than 1,024 bytes is looked at. A repository in which the report comes to one, of a file, of a directory or at the end of a link, is partial; one inside a directory that is not looked in, such as `node_modules`, does not matter. An import or an include that is itself written longer than that is passed over, and does not set `partial`. The text of a link may be longer, as long as the paths it leads through are not.

The work itself has a budget, counted in units: every file-system call, every directory entry, every byte read, parsed or searched, and every byte kept for the report costs some. Only what you configured is looked at without one: the paths of the repositories and of your directories, and the names and times of the session transcripts. Listing the files of a repository, or of one of your two directories, has a budget of about 16 million units, and a quarter as much again for the directories of rules that links lead to outside it. Each of the Broken, Drift and Risk rules, which read the files, then has a budget of its own, of 4 to 32 million units, so that a repository that uses up what one rule may spend loses no finding of another.

A budget is also a limit on time. The rates are set so that a unit takes well under 100 nanoseconds, but nothing depends on their being right: each budget is given 100 nanoseconds a unit on the clock, from its first unit, and ends when that time is over even if units are left. So listing a repository's files takes about 2.1 seconds at most, and the listing and all the rules about 7.5 seconds, whatever the repository holds. The clock is looked at between steps of the work; it does not interrupt a single file-system call that hangs, on a network mount for instance.

A repository that uses up a budget, runs out of its time or reaches a limit is listed as far as it got, and has `partial` set. The exceptions are the limits said above not to set it, and a file over 256 KB whose imports are not looked for, such as a Copilot `*.instructions.md` file. What is said of a partial repository goes by what was looked at:

- Its `tokens` may be too low.
- A file of its own that it did not get to, for lack of time or because of the limit of files, and that another repository or your own files import, is listed under it as `import` with no `tools`, as one that it does not use would be, though it may use it. The same can happen to a file of yours when `userPartial` is set.
- When the listing was cut short, or some frontmatter or a file with imports was not read in full, the repository is not reported as having no instruction file, and the Wrong Tool and Drift rules say nothing about it. The Broken and Risk rules still look at the files that were listed.
- When it was a rule that could not finish, it reports what it found until then, and the other rules are not affected.

A directory that cannot be read is no limit. It is passed over, and sets `partial` only when it is a rules directory or inside one, and no link leads to it outside the repository. While the repository has one, no glob of it is reported as matching nothing.

The server's log names up to ten of what is partial: your own files first, when `userPartial` is set, then repositories.

The whole report has one minute. When that is over, what is finished is returned, and every repository and your own files are marked partial, those that were looked through included, since not every rule has seen them. The repositories that were not reached are listed with no files, and no further rule starts. Such a report is kept like any other, until the next scan or refresh. One repository cannot use up the minute, but about eight that each take all of their time can: the whole report is then partial. When the minute is over, `sessions30d` may be too low, and is 0 for a repository that was not reached.

Frontmatter and Taskfiles are YAML from the repository. Frontmatter that names `paths` or `applyTo` twice, or does not parse, is not used at all: a rule is then listed as loading always, and a Copilot `*.instructions.md` file as loading by path, with no patterns. The frontmatter of a rule that is over its limit, merges mappings with `<<`, or has a pattern of `paths` that was left out, for its length or for being past the first 100, may scope the file to paths that were not read: such a rule is listed as loading by path, not always, and is not counted in what a session starts with. A YAML list of more than 100 items counts as having a pattern left out, even when the extra item is blank, and so sets `partial`. A rule or a `*.instructions.md` file that opens with `---` and never closes it is taken for frontmatter as a whole: over 16 KB, it sets `partial`, and a rule is then listed as loading by path.

A Taskfile is read only when it is inside the repository and outside `.git`; one that is over a limit, does not parse, merges mappings with `<<`, or is included from elsewhere may define any task, so no task is reported as undefined against it. The namespace of an include on its own, as in `task docs`, is never reported. A Taskfile or a Makefile that is a link out of the repository counts as being there, whatever the link leads to.

The Drift rule takes a main file over 256 KB for one with text of its own, never for a pointer to `AGENTS.md`.

`paths` and `applyTo` are each a YAML list, with one pattern to an item, or a text that separates patterns by commas outside braces. A tool may also split an item of a list at its commas, so an item that has some, outside braces, is reported only when neither the whole of it nor any of those parts matches.

A glob is checked against the repository's files, except those under `.git`, `node_modules` and `.claude/worktrees`: a glob that names one of those directories is not checked, and one that could match inside a `node_modules` or `.claude/worktrees` directory that is there, such as `**/*.ts` beside `node_modules`, is not reported. [Claude Code](https://code.claude.com/docs/en/memory#path-specific-rules) and [GitHub Copilot](https://docs.github.com/en/copilot/how-tos/configure-custom-instructions/add-repository-instructions) each document how they match `paths` and `applyTo`. The check reads `*` as staying within one directory, as Copilot does; Claude Code documents that a pattern such as `*.md` matches at any depth, so a rule of Claude's with a pattern that is reported may still load. A pattern that is the path of a directory, such as `src/api`, is not reported, though no file is called that. Braces without a comma, as in `app/{id}`, are read as themselves, which neither documents. `[...]` is one of a set of characters, as Claude Code documents; so that a directory such as `[slug]` is not called missing, a glob is also not reported when a directory or a file is named like the part of it that has the brackets. Neither is a glob checked that uses syntax the check does not read as every tool does: a backslash, a group such as `@(a|b)`, or a range such as `{1..3}`. The pattern of a file placed in a subdirectory is that directory, which is never reported. Where a repository holds a link that leads out of it at any step, or to nothing, the link is not followed for this check and no glob of that repository is reported as matching nothing. That includes a link that goes out and comes back, and one written as an absolute path, even to the repository itself.

A link from a repository's rules, or one a repository holds on the way to your own rules, to a directory outside the repository, your home and the tools' directories is not followed. Neither is a directory of rules, yours included, that is a `.git` directory, is inside one or is reached through a link in one. So the rules of a repository that is itself inside a `.git` directory are not listed, and one with only rules is reported as having no instruction file. A CI workflows directory that a link takes out of the repository is not counted as automation, and does not set `partial` however many entries it has. One inside the repository is counted up to its entry limit, and reaching that limit sets `partial`, since a workflow may be among the entries not read.

`@path` imports are not read from code blocks, fenced or indented, from code spans or from HTML comments, and a `#` part of a reference is left out of its path. Claude Code documents the first for fenced blocks and code spans only; the rest is the report's own reading. Code spans and comments are taken from the left, so a `<!--` in a span opens no comment.

The `@` of an import is at the start of a line, or follows a space, the `|` of a table or an HTML tag, with any of `*`, `_`, `~`, `(`, `[` and `{` in between. A reference that leads nowhere is looked up again without anything from a `<`, `&`, `](` or `][` on, and without the `*`, `_`, `~`, `|`, `\`, `…` and punctuation then at its end, as emphasis, a table cell, HTML or a link puts them there. So `**@AGENTS.md**` imports `AGENTS.md`. If that is no file either, a reference that had such an ending is taken for a mention, and `**@./missing.md**` is not reported.

A repository chooses where its imports and links lead, so some things about paths outside it show in the report:

- **Whether a path exists, wherever it is.** An import, or a symbolic link in the place of an instruction file, is listed when its target is a file, with its size, the tokens that come of it and the time it was last changed. It is reported as broken when nothing is there. A directory is neither.
- **Which reference to nothing counts as an import.** Only one with no such ending of Markdown or HTML that is written as a path to a file (starting `~/`, `./`, `../` or `/`, with an extension) or ends in the extension of a text or configuration file (`.md`, `.markdown`, `.mdc`, `.txt`, `.json`, `.yaml`, `.yml`, `.toml`). So a handle, a package name or a version number is not reported, and neither is a missing `@src/app.ts`, which `@./src/app.ts` would be.
- **The names in a directory of rules.** A rules directory, or a directory in it, may be a link to any directory in your home or the tools' directories, outside `.git`. Every `.md` file there and in the directories below, to the depth of 8 that a rules directory is looked through, is then listed with its path, size and time; for Copilot's instructions, every `.instructions.md` file. These files count towards the repository's limits of files and work like any other. What else is in the directory leaves `partial` as it is.
- **Where links lead.** `linkTarget` is the path at the end of every link on the way, those outside the repository included. For a link to nothing it is what that link names, a relative name being taken from where the link is listed. That link need not be one the repository holds: in a linked directory it is one found there, so a link of yours there that leads to nothing shows its target, here and in the finding.
- **What a text file holds, as far as it may be read.** For a file that [Read an Instruction File](#read-an-instruction-file) would serve, that is the imports in it, its patterns, the tasks it names that no Taskfile of the repository defines, and the line of anything that looks like a credential. For a `CLAUDE.md` or `copilot-instructions.md` at the root, the Drift rule also shows whether it holds more than a pointer to `AGENTS.md`.
- **Whether something is there, by other ways.** Where a Taskfile, a Makefile or the workflows directory is a link that goes out of the repository and comes back, what is said of tasks and automation can tell whether the link arrives. A link, an `@import` or a Taskfile include that goes into a directory outside, followed by a name that makes the path too long to be looked at, can leave the repository partial where that directory exists, and does not where it does not. What is said of tasks and automation can tell the same of a Taskfile or workflows link that goes through the repository's own `.git` directory, and of an include whose path goes through a link that leaves and returns.
- **Names in a repository's own `.git`.** A link in a repository to its own `.git` directory, or through it, is followed for the glob check, so whether a glob is reported can tell whether a name, such as that of a branch, is there.
- **Whether a directory exists, by way of `..`.** The target of a link from a repository's rules (`.claude/rules`, a link inside it or `.github/instructions`) can go through `<path>/..` and back into the repository. Its rules are then listed if there is a directory at `<path>`, wherever that is; if there is none they are not, and a repository with no other instruction file is reported as having none. A symbolic link in the place of an instruction file tells it too: it is reported as broken if there is no directory at `<path>`. `<path>` can be in a `.git` directory: `.git/refs/heads/feat/../../../../docs` tells whether there is a directory `feat` there.
- **What is at the end of a chain of repositories.** A rules link that goes through the links of more than 8 repositories leaves the repository partial only if something is at its end.

#### Rules in a directory outside

A repository chooses which directory outside it a link among its rules leads to. If a limit reached there set `partial`, the repository could fill its own rules up to just below the limit and so show how many entries that directory has, or whether it has a directory in it. So the entries, the work and the time spent there are counted apart from the repository's own, and running out of them, or a directory there that cannot be read, sets nothing. The repository's own rules are looked through first and are marked as before. "Outside" is outside the repository, or outside another one that holds a link on the way; all that is below such a directory counts as outside too.

The price is that rules can be missing from the list without a sign of it: those past the first 10,000 entries of all such directories together, in directories below the depth of 8, or with a path that is too long. A repository whose only instruction files are among those is reported as having none, and one whose only files for Claude Code are, as having files for Copilot only. A link in your own rules sets `userPartial` as your own directories do, unless it goes through a link that a repository holds and out of that repository.

A repository has no way to read any of this: the report goes only to you. The content of a file is served only as [Read an Instruction File](#read-an-instruction-file) allows.

A report is made on the first request, after a [scan](../sync-and-scan/#scan), on a refresh, after an [agent session](../websockets/#agent-session) in a terminal, and when the tracked repositories have changed. A request waits only when there is no report for the repositories tracked now. `500` when the server is stopping before a report is made.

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
| `403` | The link leads to no file, or into a `.git` directory or through a link in one, or the file is not one whose content is read. A repository's own files are read whatever their name. Anything else, your own files included, must be Markdown or text (`.md`, `.markdown`, `.mdc`, `.txt`), and a repository reaches it only in your home or the tools' directories. `~/.claude/CLAUDE.md` and Copilot's `copilot-instructions.md` count as text whatever their links lead to, but a link held by a repository, the tools' directories included, leads them to a file that is not text only inside that repository. An imported file also has to satisfy every repository on the chain of imports, and a file reached through symbolic links every repository that holds one of those links. Not counted are the links on the way to your home, the tools' directories and the repositories, those of a home that is itself a repository, and, for text, those of a tool's own directory: a link in `~/.claude/rules` may lead to text anywhere. A path through more than 40 symbolic links is not followed, as the system itself refuses it |
| `404` | No such `id` in the report |
| `409` | The file was removed, or its path leads to another file, since it was listed. Refresh the report |

## Open an Instruction File

```
POST /api/instructions/files/:id/open
```

Opens the file in the configured [editor](../../configuration/repositories-and-sync/#editor), or for a symbolic link the file it leads to. No body. The response, and the errors about the editor, are those of [Open in Editor](../repositories/#open-in-editor); a file that cannot be read is refused as above.

## Fix a Finding

```
POST /api/instructions/findings/:id/fix
```

```json
{ "fix": "migrate" }
```

Makes a [proposal](#proposals) that fixes a `wrong_tool` or `drift` finding in fixed steps, with no agent, and answers with its id. Nothing is written to an instruction file until you apply it.

```json
{ "proposalId": "0f8e7d6c5b4a39281706f5e4d3c2b1a0" }
```

The files it takes away, the sources, are the tool's own files that the finding is about. For `drift` they are `CLAUDE.md`, `.claude/CLAUDE.md` and `.github/copilot-instructions.md` at the root; for `wrong_tool`, that Copilot file and the `.instructions.md` files. `AGENTS.md` is never one, and neither is a file that only points to it.

| `fix` | The proposal |
|-------|--------------|
| `remove` | Removes the sources, those that load only for some paths included |
| `migrate` | Moves their text into the root `AGENTS.md`, which is made if there is none, and removes them. `AGENTS.md` keeps its text and gains each source's under a heading that names the file. Text it already holds, line for line, is not added again. Frontmatter is left out, and so is a line that only imports `AGENTS.md` or another source |

A source that stays is named in the proposal's `reason`, with why:

- It is a symbolic link, is reached through one, or has a link leading to it. A fix neither removes a link nor edits through one.
- Only Copilot code review reads it: its frontmatter has `excludeAgent: "cloud-agent"`.
- With `migrate`, it loads only for some paths (an `applyTo` other than `**`, or a directory below the root), since in `AGENTS.md` it would always load.
- With `migrate`, it is not at the root and imports a file by a relative path, which would lead elsewhere from there.

The request is refused, with `403`, when:

- The repository was not looked through in full, a source or `AGENTS.md` cannot be read in full, or no source is left to take away.
- A file that stays imports a source.
- Claude would lose what it read: it would not read `AGENTS.md` (a `CLAUDE.md` or `CLAUDE.local.md` at the root or above takes its place), or it would be left with no file. `remove` is allowed where Claude already reads none.
- With `migrate`, a tool would start with the same text twice, or `AGENTS.md` is a link that would have to be edited.

| Status | Why |
|--------|-----|
| `400` | The body is not exactly `{"fix": "remove"}` or `{"fix": "migrate"}` |
| `403` | As above, or the proposal could not be applied ([Apply](#apply-discard-or-undo-a-proposal)) |
| `404` | The current report has no such finding |
| `409` | An [agent session](../websockets/#agent-session) is open in the repository |
| `422` | The finding's kind has no fix, or the proposal would change more than 8 files |

## Proposals

A proposal is a change to up to 8 instruction files, all of one repository or all your own. It is written only when you approve it. [ADR 032](../../adrs/032-writing-approved-instruction-files/) has the rules it is held to.

```
GET /api/instructions/proposals
```

```json
{
  "proposals": [{
    "id": "0f8e7d6c5b4a39281706f5e4d3c2b1a0",
    "status": "open",
    "createdAt": "2026-01-10T09:05:00Z", "changedAt": "2026-01-10T09:05:00Z",
    "findingId": "...", "fileId": "5f2b0c9a1d3e4f60718293a4b5c6d7e8", "repoId": "home-user-Git-my-project",
    "realRepoId": "home-user-Git-my-project",
    "reason": "Says the same in fewer words.", "pass": "tighten", "tool": "claude",
    "files": [{ "path": "~/Git/my-project/CLAUDE.md", "action": "change" }],
    "undoable": false
  }],
  "undoLost": [],
  "dropped": [],
  "agentRepoIds": []
}
```

The newest come first. The list has an agent's drafts (`open`), what was `applied`, what is `unfinished`, and what was `discarded` while unfinished. It leaves out the `undone` ones and the previews: the open proposals that a [fix](#fix-a-finding) made, of which only the newest is kept. Reading it, and each new report, deletes the open proposals that can no longer be applied. Making a proposal by a pass deletes an open one for the same file. `undoable` is true for an applied one whose files hold what it wrote and that no later one wrote to. `repoId` is empty for your own files. `realRepoId` is the tracked repository whose checkout the files are in, which one of your own has when a link leads into it. `tool` is empty when no agent made it. `action` is `create`, `change` or `remove`. A proposal that cannot be read is left out, and named in the server's log. At most 200 are kept. To make room, the oldest `discarded` ones go first, then the `undone`, then the `open`; an `applied` one only when none of those is left, and last those that are `unfinished` or were discarded while they were. One whose file cannot be read is not dropped.

`undoLost` is empty until a proposal is dropped whose writes could still be undone: an `applied` or `unfinished` one, one discarded while `unfinished`, or a damaged one that had copies. It names the last 20 such, the last one first, and they stay across restarts until 20 newer ones have come. Each has the `id`, `createdAt`, `droppedAt` and the `files` as above (empty for a damaged one). Such a proposal can no longer be undone, and its copies of the replaced texts are deleted.

`dropped` names the last 20 drafts that were deleted because their files changed or went, the last one first, each with its `id`, `repoId`, `droppedAt` and `files`. `DELETE /api/instructions/proposals/dropped/:id` takes one off the list and answers `204`.

`agentRepoIds` are the repositories with an open [agent session](../websockets/#agent-session), also one that no page shows or that was started before Arcanum was restarted. A checkout that is tracked under several paths is named by the ID of each. Until it ends, a fix, a pass, `apply` and `undo` there are refused with `409`. The `open` proposals stay and can be discarded; one whose files the agent changes is deleted like any other, with an entry in `dropped`.

| `status` | Meaning |
|----------|---------|
| `open` | Waits for you |
| `applied` | Written. It can be undone |
| `undone` | Written and put back |
| `discarded` | Given up while `unfinished`. The copies of replaced texts are kept |
| `unfinished` | Being written, or interrupted, or a write failed and another could not be put back. Undo puts back the files that hold the new text, and the proposal stays `unfinished` while one holds neither the old nor the new one. It can also be discarded |

### Get a Proposal

```
GET /api/instructions/proposals/:id
```

The fields above, and:

| Field | Meaning |
|-------|---------|
| `problem` | Why it could not be applied now, or for an applied one undone. Empty if it could |
| `stale` | That is because a file no longer holds the text it has to |
| `changes[].path`, `changes[].action` | As in `files` |
| `changes[].realPath` | The file that really changes, when a link on the way (the file, a directory or the repository) makes it another one than `path` |
| `changes[].realRepoId` | The tracked repository whose checkout is written in. One of your own files has it when a link leads into a repository |
| `changes[].diff` | A unified diff from the text that is there now, or once something was written from the text that was replaced. Empty when that text may not be shown or is gone |
| `changes[].risks` | Lines of the new text that look like they hold a credential, each with its `line` and `what` it looks like. At most 50 |
| `changes[].risksCut` | There are more such lines than `risks` lists |
| `changes[].copyPath` | Where the replaced text is kept, once it was replaced |
| `changes[].problem` | Why this file cannot be changed, or the text it held not be read. Of an `unfinished` proposal, why Undo leaves this file as it is |

### Apply, Discard or Undo a Proposal

```
POST /api/instructions/proposals/:id/apply
POST /api/instructions/proposals/:id/discard
POST /api/instructions/proposals/:id/undo
```

`apply` takes the body `{"mode": "write"}`, the only mode, and refuses any other field and anything after the object. The other two take no body. `apply` and `undo` return the proposal as [Get a Proposal](#get-a-proposal) does, and delete the open ones for the same files. `discard` answers `204`.

Applying writes every file or none, in place; one that is rolled back may leave a directory it made for a new file. Changes to a repository are left uncommitted in its checkout. Both write the files that were named when the proposal was made: where a link, a repository or a tool's directory leads elsewhere by then, the request is refused. Undoing also accepts a file or directory that was renamed only in case, on a file system that ignores case. Undoing an `applied` proposal puts every file back or none, and only if each still holds what was written: a removed file returns, and a created one goes. A file keeps its permission bits, but not a POSIX ACL, which can leave its group able to do more than before ([ADR 032](../../adrs/032-writing-approved-instruction-files/#negative-consequences)). Undoing an `unfinished` one puts back each file that it can, answers `200` with the proposal still `unfinished`, and says in `changes[].problem` what it left; when it can put back none, the request fails as in the table below. A proposal never removes a symbolic link: making or applying one whose removal names a link is refused. Changing a file through a link is allowed. Applying and undoing list the instruction files again in the background.

`discard` deletes an `open` proposal. An `unfinished` one is kept as `discarded`, and `undo` can then no longer be tried on it: its copies stay, in the places that `changes[].copyPath` gives. It changes none of the proposal's files, and removes a temporary file that a crash left.

| Status | Why |
|--------|-----|
| `400` | The body of `apply` is not the one above |
| `403` | A file may not be changed: it is not in the report any more, is not an instruction file, is also a skill, an agent or the like of its repository by [a link](../../adrs/032-writing-approved-instruction-files/#decision-outcome), is over 256 KB or not writable, or its links lead out of where it may be; it would remove a symbolic link, or two of its changes are to one file |
| `404` | No such proposal |
| `409` | A file no longer holds the text it has to or is another file than the proposal was made for, the proposal's `status` does not allow the step, or the repository is being changed by something else or has an open agent session |
| `500` | The stored proposal or a copy of a text is damaged, or a file could not be written |
| `503` | The server is stopping |

## Passes

A pass has an agent work on one of the files in the background, and makes a [proposal](#proposals) of its answer. The agent has no tools, and changes nothing itself: [ADR 034](../../adrs/034-background-passes-without-tools/) has the rules.

```
POST /api/instructions/passes
GET  /api/instructions/passes/current
POST /api/instructions/passes/current/cancel
```

**Start** takes a `kind` and one target, and refuses any other field:

```json
{ "kind": "tighten", "fileId": "5f2b0c9a1d3e4f60718293a4b5c6d7e8" }
```

`tighten`, the only kind, asks for a shorter text with the same rules, and needs a `fileId` of the last report. `repoId` is the target of a pass on a repository, of which there is no kind yet. The text of the file is sent to the model of the CLI that runs: Claude for a file that only Claude Code reads, Copilot for one that only Copilot reads, and the `activeTool` for any other, or the other CLI where that one is not installed. It answers `202` at once. All three routes return:

```json
{
  "pass": {
    "id": "c0ffee00c0ffee00c0ffee00c0ffee00",
    "kind": "tighten",
    "fileId": "5f2b0c9a1d3e4f60718293a4b5c6d7e8", "repoId": "home-user-Git-my-project",
    "tool": "claude", "status": "running", "startedAt": "2026-01-10T09:04:00Z",
    "output": [], "error": "", "proposalId": ""
  }
}
```

| `status` | Meaning |
|----------|---------|
| `running` | Under way, for up to 10 minutes |
| `succeeded` | It made the proposal `proposalId`, which waits for you |
| `failed` | `error` says why: the CLI failed or took too long, its answer was not the text that was asked for, was not shorter, would have added frontmatter or was wrapped in a code fence, or the file changed meanwhile |
| `stopped` | Cancelled, or cut off when the server stopped |

`output` is the end of what the CLI printed, at most 200 lines and 64 KB. It usually prints nothing until it is done.

**Current** is the pass that runs, or else the last one since the server started. `pass` is absent when there is none, and once the proposal it made was discarded or has been deleted: the output goes with it.

**Cancel** stops the pass, and answers with it before that has ended. One that is cancelled while its proposal is being stored can still succeed.

| Status | Why |
|--------|-----|
| `400` | The body is not a known `kind` with the one target it needs |
| `404` | The file is not in the report; for a cancel, nothing is running |
| `409` | Another pass is running, neither CLI is on the service's `PATH`, the file was replaced since it was listed, or an agent session is open in its repository |
| `422` | No pass is made on this file: it has at most 500 tokens and no `weight` finding names it, its content is not served, it is over 256 KB or not UTF-8, it holds no text, it starts with `---` without frontmatter that Arcanum reads, its frontmatter has `---` inside a line, or it is not a file that a proposal may change, such as a note that an instruction file imports |
| `503` | The server is stopping |

## Start an Agent Session

```
POST /api/instructions/agent-sessions
```

```json
{ "repoId": "L2hvbWUvdXNlci9HaXQvbXktcHJvamVjdA", "kind": "draft" }
```

Starts an [agent session](../websockets/#agent-session) in a [background job](../jobs/) and answers once it runs. If a proposal is being applied or undone in the repository at that moment, it waits for that to end first:

```json
{ "jobId": "4kq7…" }
```

Attach to it with `/ws/terminal/agent?job=<jobId>`. `kind` is `draft`, `shared_source` or `work`. A body with anything else gets `400`.

```
POST /api/instructions/agent-sessions/:jobId/resume
```

Starts a new job that goes on with the conversation of a session that has ended, and answers with the id of the new job. No body. Only sessions of Claude Code can be resumed: those whose job has a `session.id`.

| Status | Why |
|--------|-----|
| `400` | The body, or an unknown `kind` |
| `404` | No tracked repository has that `repoId`, or no session that `jobId` |
| `409` | The repository has a session already, a file of it is being shortened by a [pass](#passes), 4 run in all, the AI CLI was not found, or the session to resume has not ended or has no id. With `"code": "session_live"` its conversation is open elsewhere |
| `503` | With `"code": "jobs_unavailable"`: [jobs cannot be run](../jobs/#runtime) here. A [session without one](../websockets/#without-background-jobs) still can. Without a `code`: the server is stopping |
| `500` | The instruction files could not be read, or the agent did not start within 5 seconds or ended before it did. `error` says why |

## Check the Setup

```
GET /api/instructions/setup
```

```json
[
  { "id": "rung", "name": "rung", "state": "present", "detail": "0.5.11", "command": "", "installable": false, "tool": "" },
  { "id": "pueue", "name": "pueue", "state": "missing", "detail": "not found", "command": "cargo install --locked pueue --version '~4.0'", "installable": false, "tool": "" }
]
```

Which of the tools that work on instruction files are installed. It is checked on each request, and this request installs nothing. `command` is for you to run. `installable` is true for a missing part that Arcanum can [install itself](#install-a-part-of-the-setup). `tool` is `claude` or `copilot` when only that one goes without the missing part, and is empty otherwise.

| `id` | Present when |
|------|--------------|
| `claude`, `copilot`, `rung` | The program is on the service's `PATH`. `detail` is its `--version`, given 5 seconds |
| `pueue` | `pueue` and `pueued` are on the service's `PATH`, in a [version that jobs can use](../jobs/#runtime). `detail` is the version and `ready`, `starts with the first job` or `switched off in Settings`, or what is wrong |
| `rung-skill` | `skills/rung/SKILL.md` is in the user directory of each tool that has one, Claude's when neither does |
| `playbook` | The five rules of the [agentic-dev playbook](https://github.com/duplicateguid/agentic-dev/tree/main/playbook) are in `~/.claude/rules` |
| `claude-md-management` | The plugin is in `~/.claude/plugins/installed_plugins.json` |

`CLAUDE_CONFIG_DIR` and `COPILOT_HOME` move the two user directories.

## Install a Part of the Setup

```
POST   /api/instructions/setup/:id/preview
POST   /api/instructions/setup/:id/install
GET    /api/instructions/setup/:id/status
DELETE /api/instructions/setup/:id/install
```

`:id` is that of a row of the setup, and all that is taken from the request: a body is not read. A row is `installable` when it is missing, and:

| `id` | Needs |
|------|-------|
| `rung-skill` | `rung` on the service's `PATH` |
| `claude-md-management` | `claude` on the service's `PATH`, and an installed plugins file that can be read, if there is one. The `claude-plugins-official` marketplace is added first when Claude Code does not have it |
| `playbook` | `python3` on the service's `PATH`, and a tracked repository whose `origin` is `duplicateguid/agentic-dev` on GitHub. Where some of the rules are already links into a checkout, it has to be that one |

The others are for you to install with their `command`. [ADR 033](../../adrs/033-setup-installs-from-the-daemon/) has the reasons.

**Preview** says what an install would do. For the playbook it runs the checkout's `install.py` with `--dry-run`, for up to a minute: that it changes nothing holds only if the script honours the option. The script runs before the response names it, so a client should show its path, which the row's `command` contains, before calling preview.

```json
{
  "id": "playbook",
  "commands": ["/usr/bin/python3 -I /home/user/Git/agentic-dev/playbook/install.py --target=/home/user/.claude"],
  "script": "/home/user/Git/agentic-dev/playbook/install.py",
  "output": ["link: /home/user/.claude/rules/planning.md <- /home/user/Git/agentic-dev/playbook/rules/planning.md"],
  "error": ""
}
```

`script` is the file of a repository that would be run, and is empty for the others, as is `output`. `output` is the last 200 lines that the dry run printed, a line over 4 KiB cut and marked `[cut]`. When there were more, a line before them says how many: `[lines left out before these: 12]`. A very long line may be shown in several pieces, each counted as a line. With an `error`, the dry run failed, in which case `output` says why, or it printed more than 1 MiB, or it left something running that still held its output, so that not all of it was read; the part cannot be installed then.

**Install** runs what the last preview of the part showed, in the background, and answers `202` with its status. A preview can be used once, within ten minutes. If the playbook's script or any of the output of its dry run has changed since, also in lines that were not shown, the install fails and changes nothing. It does so too when the dry run that it repeats is refused. One preview or install runs at a time, and an install has five minutes.

**Status** is the last install of the part since the server started:

```json
{ "id": "playbook", "state": "running", "output": ["link: ..."], "error": "" }
```

| `state` | Meaning |
|---------|---------|
| `idle` | None yet |
| `running` | Under way. It lasts until the instruction files have been read again, so the report is up to date once it is over |
| `succeeded` | The part was found afterwards, also when a cancel or a stop of the server came after it was in place |
| `failed` | `error` says why. That includes a part that is still missing although the installer reported no error |
| `stopped` | Cancelled, or cut off when the server stopped, with the part still missing. What it had done stays |

`output` is the last 200 lines that the commands printed, long ones cut as in a preview.

**Cancel** (`DELETE`) stops the install, and answers `202` with the status before that has ended.

| Status | Why |
|--------|-----|
| `404` | No such `id`; for a cancel, nothing that can still be stopped |
| `409` | The part is not installable, another preview or install is running, or there is no preview to install |
| `503` | The server is stopping |
