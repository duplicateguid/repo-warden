---
date: '2026-12-31'
title: 'A View of the Instruction Files for Each Scope'
draft: false
icon: "account_tree"
description: 'Each repository, and the user, keeps its own view of the files it reaches. A file is owned by where its path is, and the report says of it what its owner sees.'
weight: 31
tags: ["architecture", "security"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-31 |

## Context and Problem Statement

A file in the instructions report can be reached by several scopes: the user's own files, and each tracked repository. A repository may import the user's files or another repository's, and a file can have a second name through a symbolic link. Each scope reads it for other tools, loads it in another way and may read it with other rights.

The report kept one record for each file, with rules for who may write to it ([ADR 030](../030-bounded-instructions-report/)). Two reviews in a row found ways around those rules. A repository could take over a file that the user imported, and so lower the user's token total. A file that its owner reached with too little budget to read its imports gave the importer a false finding. Which scope came first changed the answer. Who owns a file, and whose knowledge of it does the report show?

## Considered Options

1. **Keep one record for each file**, and add a rule for each way around that is found
2. **A view of its own for each scope**, with the owner's shown in the report
3. **A record for each scope and file in the API**
4. **Follow no import into another repository or the user's files**

## Decision Outcome

Chosen option: **a view for each scope**.

- **A scope keeps its own view of every file it reaches**: the tools, how it loads, the imports it saw and whether it may read the file. Its rules and its token count go by that view, and no other owner's scope changes it. The report puts views together in places: `repos[].tokens` adds the user's to the repository's own.
- **The report says of a file what its owner's view is.** A file that its owner does not use, and only others import, is listed once under its owner with `loads` set to `import` and no tools. Its owner gets no finding for it. A credential in it is reported for each importer that may read it, at that one's cost.
- **Ownership goes by the place of the path itself.** A file is owned by the innermost repository whose root its path is in, or else by the user. Only links on the way to a repository's root are followed for this, not the file's own: a rule in `~/.claude/rules` that links into a repository stays the user's, and a `CLAUDE.md` that links to a file of the user's is the repository's. Going by the file at the end of the links would move rules that the user keeps in a repository of dotfiles out of "Your instructions". It never depends on which scope came first. Where two tracked links lead to one directory and neither repository is tracked at its own path, a file reached by that path is the one's that is listed last.
- **Both user directories are one owner**, the user, even where one of them is a tracked repository.
- **`repos[].fileIds` and `repos[].tokens` answer different questions.** `fileIds` is what the repository holds, and leaves out a file of another owner that it imports. `tokens` is what its sessions start with, and counts such a file. Both were kept, so that the cost of what is imported from elsewhere stays visible.
- **What a scope holds comes first.** It lists its own files, then follows its own imports, and then those of other owners, which get a quarter of its limits of files and imports.

### Positive Consequences

- Where the owner was looked through in full, what is said of the files it uses, the user's or a repository's, is the same with and without another repository that imports them, and in every order. A test compares the two.
- An import is judged with the rights of the scope that follows it, not with those of whoever read the file first.
- No field was added to the API or removed from it.

### Negative Consequences

- A file that several scopes reach is followed by each, at a cost to each budget.
- `repos[].fileIds` no longer lists what a repository imports from elsewhere, so its files do not add up to its `tokens`.
- A file with two names, one of the user's and one in a repository, is listed twice, once for each owner.
- `~/.claude` tracked as a repository lists no files of its own, and can be reported as having none.

## Pros and Cons of the Options

### One record with more rules

- Good, because it is the smallest change
- Bad, because two reviews found it wrong, and every new field needs its own rule for who may write it

### A record for each scope and file in the API

- Good, because the dashboard could show how each repository reaches a file
- Bad, because the ids of files, and the endpoint that reads one by id, would have to change, and the user would see the same file many times

### No imports into other repositories or the user's files

- Good, because no scope could then say anything about another's files
- Bad, because shared instruction files are common, as in [ADR 030](../030-bounded-instructions-report/#follow-nothing-outside-a-repository)

## Links

- Refines [ADR 030](../030-bounded-instructions-report/)
- What the fields mean: [API](../../api-reference/instructions/#list-instruction-files)
