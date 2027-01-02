---
date: '2026-12-31'
title: 'Writing Approved Instruction Files'
draft: false
icon: "edit_document"
description: 'A stored proposal is written only on approval, to known places, through directories that were checked for links, all files or none, and with a copy of what it replaced.'
weight: 32
tags: ["architecture", "security"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-31 |

## Context and Problem Statement

[ADR 029](../029-instruction-files-findings-and-writes/) lets Arcanum change an instruction file once the user approves. Those files are in the home directory and in repositories whose content is not to be trusted. A repository can hold links that lead anywhere, and files change between a proposal and its approval. The rules for what the report may read ([ADR 030](../030-bounded-instructions-report/)) allow far more than may be written. What may an approved proposal write, how is a write made safe, and where are proposals kept?

## Considered Options

1. **Reuse the report's read rules** for writing
2. **A write boundary of its own**, writing in place, uncommitted
3. **A branch and a pull request** for each change to a repository

For storage: a JSON file for each proposal, one file for all of them, or a database.

## Decision Outcome

Chosen option: **a write boundary of its own**, in `internal/instructions/proposal`, whose `Apply` and `Undo` are the only code of Arcanum that itself writes instruction files. It has seven rules, each with tests of its name.

The rules do not cover what another program that Arcanum starts writes. An agent session that the user steers in a terminal changes files as its permission prompts allow ([ADR 029](../029-instruction-files-findings-and-writes/)). A setup install of the playbook, confirmed after a preview, runs the playbook's script, which links rules into Claude's directory with no proposal, copy or undo ([ADR 033](../033-setup-installs-from-the-daemon/)). Arcanum does not pass the script the option that replaces what is there, but what the script does is up to the checkout.

- **W-1, only known places.** A proposal changes or removes a file of the current report, or creates one of a fixed list: `AGENTS.md` at the root of a repository, and for the user `CLAUDE.md` and `rules/<name>.md` in Claude's directory and `copilot-instructions.md` in Copilot's. Being in the report is not enough, since an import can name any file: a file is refused by its place and name if those make it settings, a hook, a skill, an agent, a command or memory, or if it is in `.git` or is not text. A file that is one of these only because a link leads to it is refused for the links described below, and not for every link. A directory whose name starts with a dot and is not one of a coding agent's known directories counts as another program's: in it only `rules/`, `instructions/` and files with the name of an instruction file are accepted. A request names a proposal, and never a path or a text.

  A file system can take several spellings of a name for one: in another case, in another Unicode form, or as a short name. So these rules are applied to the name that the directory's listing has, and not to the one in the report or in a link. Each part of a path is also compared, as a file, with what the file system finds under each protected name in the same directory, and is refused as that one if they are the same. This is done when the proposal is made, when it is applied and when it is undone, for the links on the way and for the root as well. A directory that can be passed through but not listed, such as one above a repository, has no listing to take the name from: there the spelling given is used, with the same lookups under the protected names. A longer list of spellings was rejected, since each file system has its own. Only for a name that nothing has yet, such as a removed file that undo brings back, is there nothing to ask: it is refused if it reads as a protected name once case, characters that do not show and a dot or space at its end are left out, and a full-width, one-dot-leader or small full stop at its start is read as a dot. That check holds for existing names too, so a file with such a name is refused on every disk.
  A tool's directory decides for its files, wherever they are tracked. A file below a tool's directory is also judged by its path there, so a repository whose root is inside it, such as `~/.claude/agents` or a plugin marketplace, has no file that the directory would not allow: `reviewer.md` there is an agent, and not the repository's instructions. This includes an `AGENTS.md` inside a skill or a marketplace. The same files are refused when they are elsewhere and the directory links to them. For that, these are followed in each tool's directory: `skills`, `agents`, `commands`, `hooks`, `memory`, `plugins`, `plugins/marketplaces` and `projects`, each link directly in one of them, and `projects/<name>/memory`. Nothing at or below where they lead is written, also not by way of an instruction file's link, except for two spellings of a link that are listed below. `rules/` and `instructions/` and the instruction files themselves can still be linked into a tracked repository (W-2). Searching a whole tool's directory for links was rejected, since Claude's holds every session's transcript; what that leaves out is listed below.

  A repository has such directories of its own: `skills`, `agents`, `commands`, `hooks`, `memory` and `plugins` in the `.claude`, `.github` and `.agents` at its root. For its files there is one rule: nothing that these lead to is written, by links at any depth, and nothing below it. They are walked with every link in them followed, also those in a directory that a link led to, in the repository or outside it. So `skills/foo/AGENTS.md` is refused where `.claude/skills` links to `skills`, and so is `docs/foo.md` where that skill's `SKILL.md` links to it. What is compared is not a path but what the file system knows a file or directory as, so the spelling of a link does not matter. The directory above it and the name without case are compared too, for a name that nothing has yet and for a file that an editor saves anew meanwhile. So an existing file beside a linked one is refused as well if its name differs from that only in case. A directory on the way that is missing is followed as if it were there, since the write can make it. Two missing names of which one is not ASCII can be one to the file system in ways that only its own tables tell, so a missing file is also refused if such a name is its own or that of a link, and both lead into one directory.

  The rule has no exceptions, and the refusal names the file and the link. An instruction file that such a directory leads to as well is refused, whatever else leads to it: the root `AGENTS.md` that is also linked as a command, rules inside a linked skill, and every file of a repository that is linked whole as a skill of its own. Three exceptions for these were tried and rejected. Each let an agent's or a skill's file be written by adding one more link, and the user can still change the file in an editor. If a directory cannot be listed, or the walk comes to more than 200,000 files, directories and steps of links, no file of that repository is written, since what was not looked at could lead to it. A draft that waits is kept then.
- **W-2, the file that really changes is checked.** Links are followed again for each write. For a repository's file, the end and every link on the way have to be inside that repository, outside `.git` and outside any repository within it. For a file of the user's, the end is in a tool's directory or, by a link, in a tracked repository; a link that a repository holds may not lead out of it. A link under a tool's directory counts as the user's own, even where that directory is itself a link into a tracked repository: only a repository inside the tool's directory holds it. The proposal stores the file that the links led to, and the repository or tool's directory it is in; applying or undoing is refused if either is another one by then, so that the file that was approved is the one written. Only Undo takes another spelling of the same one (W-4). A hard link of the file is another name, and not another spelling. A repository or tool's directory that resolves into a `.git` is never written in. The directory is then opened one part at a time from the root that was checked, refusing links, and the write is made in the open directory by renaming a new file over the old name. So no link is written through, not even one put there during the write, and neither is a second hard link of the file.
- **W-3, nothing stale is written.** Each file carries the hash of the text it replaces. All are compared before the first write, and each again just before its own. Two changes to one file are refused, also where the file system takes two spellings of a name for one. If one differs, none is written; if a write fails, those made before it are taken back. A directory that was made for a new file stays.
- **W-4, every write can be undone.** The old text is copied to a dated file first. Undo puts it back, for all files or none, if each still holds what was written, and keeps the permissions the file has then. Undo does not require the file to be in the report, which a removed one cannot be; the rest of W-1 and all of W-2 hold. A file, a directory in it or a directory above the repository can have been renamed since to another spelling that the file system takes for the same name, or be gone while the report had it in another case than the disk did. Followed with no link, the stored file and root have to come to where the links lead now: for what is there under the names the disk has, and for what is gone below the same directory and differing in case alone. Undo then writes under the names that the disk has now and, for what is gone, under those the proposal stored, and checks that place like any other. Of an unfinished proposal, Undo puts back the files that it can and reports the others. An unfinished proposal can instead be discarded, which leaves its files as they are and keeps its copies. A new text is written under a temporary name made from the proposal's id, with the target's permissions; a later apply, undo or discard removes one that a crash left.
- **W-5, proposed text is checked.** The Risk rule runs on it whenever the proposal is shown.
- **W-6, the repository is held** ([ADR 021](../021-one-lock-per-repository/)) while its checkout is written, also for a file of the user's that a link leads into it. Nothing is written while an agent session is open in the repository, and a session that is started during a write waits for it to end. Both are for the checkout, as the lock is: where it is tracked under several paths, such as its own and one through a link, a session under any of them counts. The change is left uncommitted. A proposal writes in one checkout only, as two worktrees of one repository cannot be held together.
- **W-7, bounded.** At most 8 files of 256 KB in a proposal, and 200 proposals. To make room, proposals that are not applied go first, the oldest first: the discarded ones, then the undone, then the open. An applied one, which holds the only copy of the text it replaced, goes only when none of those is left, and unfinished ones, with those discarded while unfinished, after all the rest. Their copies go with them. A proposal whose file cannot be read is never dropped; a damaged one is kept as long as an open one, or as long as an applied one if it has copies. When a proposal of any of the last three kinds is dropped (applied, unfinished, discarded while unfinished, or damaged with copies), its undo is lost: it is noted in `undo-lost.json` before it is deleted, and the list of proposals names the last 20 such.

**A proposal never removes a symbolic link.** A removal whose name is a link is refused when the proposal is made and again when it is applied. Changing a file through a link (W-2) stays, and so does removing an ordinary file. Removing links was considered and dropped, because undoing it could not be made reliable. A change of the same proposal could reach its file through the removed link, which undo then no longer found, and whether two paths go through one link depends on the file system, which can take two spellings of a name for one.

**What waits is not kept for long.** A fix that Arcanum works out itself is stored as a preview, of which there is one at most, and is deleted when its diff is closed. An agent's draft waits until it is approved or discarded, another one for the same file takes its place, or its files change: it is then deleted, and the list says so until the user dismisses it. Only what was written stays after that, with its copies.

**Storage** is one JSON file for each proposal under `instruction-proposals/` in Arcanum's own directory, readable by the user only, with the copies in `copies/` below it. A copy beside the file could be loaded as a rule, or show in `git status`. A proposal is marked `unfinished` on disk, with where its copies are, before its first file is written. So one that a crash interrupts can still be undone. Diffs, risks and whether a file is stale are not stored but worked out when they are shown, so that what the user approves is what is written. What is read back is checked like a new draft, and its paths against the rules above.

### Positive Consequences

- No content of a repository can direct a write out of it, and a mistaken approval can be taken back.
- The user reviews and commits a repository's change with their own tools.

### Negative Consequences

- A program that saves a file in the instant between the last comparison and the rename loses that text. There is no lock that editors keep to.
- A directory that is moved in that same instant takes the write with it to where it went.
- Replacing a file drops its extended attributes and its ties to other hard links. Its permission bits are kept, but a POSIX ACL is an extended attribute and goes too. While there is one, the group bits are the ACL's mask and not what the group may do, so a replaced file that had an ACL can give its group more than before, and no longer gives the users and groups the ACL named anything of their own.
- Undoing an applied change ends when 200 newer applied or unfinished proposals have taken the room.
- A link that has to go is removed by the user.
- Under `~/.claude` and `~/.copilot`, a link more than one level deep in a protected directory, such as in a skill or a group of agents, is not followed, and neither is a link from another directory, such as `output-styles`. A file that such a link leads to in a tracked repository can be changed as that repository's, and so is written through the link.
- Accepted by the user on 2027-01-01: a link directly in a protected directory under `~/.claude` or `~/.copilot` can lead a proposal to an agent's or a skill's file if its spelling goes through a missing directory and back with `..`, or if it differs from the file's only in case on a disk that ignores case. These links are still followed by path, and not by the rule for a repository's own directories.
- Of a repository's own directories, only the six named in W-1 are walked, in those three at its root. Not covered are a link from another directory of theirs, such as `.github/prompts`, a link from them into another tracked repository, whose file can be changed as that one's, a tool's directory in a subdirectory, such as `services/api/.claude`, and those of other tools, such as `.codex`. Links are also not followed in `~/.agents`, a tool's directory of the user's, and in `skills/` and `agents/` at the root of a plugin's repository.
- A tracked repository inside another one's tool directory, such as at `.claude/skills/foo` of a project, or inside `~/.agents`, is judged by its own paths only. Its files can be changed as that repository's.
- A repository that links its root, or a directory above it, as a skill or the like of its own has no file that Arcanum can change, and one that links a directory has none in that directory: not its root `AGENTS.md`, not its rules, and not the user's rules that are linked into it. The user changes them in an editor.
- A skill or an agent of a repository that links to one of the user's own files, such as `.claude/agents/r.md` to `~/.claude/rules/r.md`, does not keep that file from being changed. It is judged as the user's, and the agent changes with it.
- Where a checkout is tracked under several paths and the one that an agent session was started under is removed from Arcanum while the session is open, that session no longer keeps a proposal from being written under the others.
- A session in a job is known only from the job's record. If the records cannot be listed, or that session's record cannot be read, it counts as no session: a proposal can then be written or undone while the agent works. Only the failure to list them is logged.
- A link whose target depends on who follows it, such as one through `/proc/self/cwd`, is followed as Arcanum finds it, and can lead an agent elsewhere.
- The walk is made again for each request that has to check a file of the repository, so a repository with very many files in its skills makes these slower.
- A protected directory of the user's, or a link in it, that leads high up keeps every file there from being changed. A repository linked whole as a skill under `~/.claude/skills` so blocks writes that W-1 would otherwise allow, such as to its root `AGENTS.md` and to the user's rules that are linked into it.
- Undoing the removal of a file fails when its directory is gone too and the report had that directory in a spelling that differs from the disk's by more than case, such as in another Unicode form. Until the directory is made again, the other files of that proposal are not put back either, and the error does not say what to do. The copies are kept, and making the directory again lets it through.
- On a file system that tells cases apart, a link can be pointed, after a removal, at a directory whose name differs only in case and is not there, while the old directory is gone too. Undo cannot tell that from another spelling: it makes the old directory again and reports the file as put back, though the link does not lead to it.
- On a file system that ignores case, a file with hard links that an import spells in another case than the disk does is refused, since which of its names is meant cannot be told.
- Some files that are listed cannot be changed from Arcanum: those over 256 KB, those not writable, and those whose links lead elsewhere.

## Pros and Cons of the Options

### The report's read rules

- Good, because they exist and are tested
- Bad, because they let a repository reach text files in the whole home directory, which is harmless only for reading

### A branch and a pull request

- Good, because nothing in the checkout changes
- Bad, because the user's own files have no pull request, and a small change to a repository would need a remote and a review there

### One file for all proposals, or a database

- Good, because one read lists them all
- Bad, because every change rewrites all the texts, and one damaged file would lose them all

## Links

- Refines [ADR 029](../029-instruction-files-findings-and-writes/)
- [ADR 033](../033-setup-installs-from-the-daemon/) covers the setup installs, which these rules do not
- Routes: [API](../../api-reference/instructions/#proposals)
