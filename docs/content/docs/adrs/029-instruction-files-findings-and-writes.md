---
date: '2026-12-30'
title: 'Instruction File Findings and Writes'
draft: false
icon: "description"
description: 'Findings come from rules, a model only proposes, nothing is written without approval, and file contents are served by id only.'
weight: 29
tags: ["architecture", "ai", "security"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-30 |

## Context and Problem Statement

The dashboard shows the instruction files that Claude Code and GitHub Copilot read, in the home directory and in every tracked repository, and what is wrong with them. The text of a repository's files is not to be trusted, the files steer agents that can run commands, and serving or changing files of the home directory over HTTP is a risk. What decides that something is wrong, and what may reach a file?

## Considered Options

1. **An agent reviews the files** and reports problems, and edits them itself
2. **Fixed rules find problems**, an agent may propose changes, and the user approves every write
3. **An editor in the page**, with a route that reads and writes a path

## Decision Outcome

Chosen option: **rules find, a model only proposes, the user writes**.

- **Findings come from rules** in `internal/instructions`, so the same files give the same findings, at no cost and with no text of a repository given to a model.
- **A model only proposes.** An agent never changes a file itself. What it suggests is data until the user approves it. In the background it gets the text of one file, when the user asks for that, and no tools ([ADR 034](../034-background-passes-without-tools/)). The exception is an agent session that the user starts in a terminal and steers: it is the user's own, and changes files as the user and the agent's permission prompts allow ([ADR 007](../007-pty-terminal-and-command-allowlist/)).
- **Nothing is written without approval.** Arcanum's own code changes an instruction file only by applying a proposal that the user approved, or by undoing one at the user's request, and [ADR 032](../032-writing-approved-instruction-files/) says which files and how. For all else the user edits in their own editor. Most of the setup is a command shown as text for the user to run; three parts can be installed by Arcanum once the user confirms a preview ([ADR 033](../033-setup-installs-from-the-daemon/)). One of them, the playbook, runs its own script, which links rules into Claude's directory: those are instruction files that no proposal covers, with no copy and no undo.
- **File contents are served by id only.** A request names an id of the current report, never a path. The file is checked again when it is read, and what may be served depends on where it was found and how it was reached ([API](../../api-reference/instructions/)).

### Positive Consequences

- The tab works without an AI CLI, and its findings can be tested on fixed files.
- No request to the instructions API can read an arbitrary path, or name a path or a text to write.

### Negative Consequences

- Rules find only what they are written for, and cannot judge whether an instruction is good.
- Editing needs an editor on the machine that runs Arcanum.

## Links

- Builds on [ADR 007](../007-pty-terminal-and-command-allowlist/) and [ADR 019](../019-bounded-subprocesses/)
- Refined by [ADR 032](../032-writing-approved-instruction-files/) and [ADR 034](../034-background-passes-without-tools/)
