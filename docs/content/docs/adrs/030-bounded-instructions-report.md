---
date: '2026-12-31'
title: 'A Bounded Instructions Report'
draft: false
icon: "timer"
description: 'Each repository has a budget of work that is also a limit on time, a report that runs out of time is returned partial, and only the owner of a file decides what is said of it.'
weight: 30
tags: ["architecture", "security"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-31 |

## Context and Problem Statement

The instructions report ([ADR 029](../029-instruction-files-findings-and-writes/)) is built from files that any cloned repository controls: its instruction files, their imports and symbolic links, its Taskfiles, its directory tree. The server builds it for all repositories under a one-minute deadline, and failed the whole request when the deadline passed.

The work was first bounded by counting it: every file-system call and every byte costs units of a budget. Two independent reviews each found work that was counted too low, a glob set and `..` in a link's target among them, so that one repository still took the whole minute and left the tab with an error for every repository. They also found that a repository could change what the report said of another repository's files by importing them. Counting alone holds only as long as every rate is right, and each new piece of code is a new rate to get wrong.

## Considered Options

1. **Keep counting, fix each rate** as it is found to be wrong
2. **Add a clock to the count, and return a partial report** when time runs out
3. **Ask the user to trust a repository** before its links and imports are followed outside it
4. **Follow nothing outside a repository**
5. **Look at each repository in a subprocess** with a memory and time limit of its own

## Decision Outcome

Chosen option: **a clock in the count, a partial report, and records that only their owner writes**.

- **A budget is also a limit on time.** Each budget of units gets 100 nanoseconds a unit on the clock and ends when that is over, whatever was counted. A rate that is too low now costs a repository part of its own listing, not everyone's report. The count stays: it bounds memory, and it is what tests check, since a count does not vary from run to run.
- **Out of time means partial, not failed.** A repository that reaches a limit has `partial` set in the response, and so do the repositories not reached when the minute is over. The dashboard says so under the repository's name. Rules that conclude from the absence of something say nothing of a partial repository.
- **Only the owner of a file decides what is said of it.** A repository that imports or links to a file of another repository, or of the user, follows it with its own rights and budget, and changes nothing in that file's record. It lists as its own only the files it holds.
- **No path over 1,024 bytes is looked at.** The cost of most steps grows with the length of the path, so a short limit keeps every step cheap.

### Positive Consequences

- The time one repository can take no longer depends on every rate being right.
- A report is never withheld from all repositories because of one.
- The API and the dashboard show which repositories are incomplete; before, only the server's log did.

### Negative Consequences

- The response has two new fields, `repos[].partial` and `userPartial`.
- A repository with a path over 1,024 bytes is always partial.
- The clock is read between steps, so one file-system call that hangs is not interrupted.
- A partial report is cached like a full one, until the next scan or refresh.
- Several repositories that each use all of their time can still use up the minute; those after them are partial.

## Pros and Cons of the Options

### Keep counting, fix each rate

- Good, because it changes neither the design nor the API
- Bad, because two reviews in a row found a rate that was wrong, and nothing shows that the next one would not

### A trust step by the user

- Good, because an untrusted repository would cost almost nothing
- Bad, because the tab would show little for a repository until the user acts, and a user asked for every clone learns to agree without looking
- Held back, not ruled out: it can be added on top of this decision if the limits prove not to be enough

### Follow nothing outside a repository

- Good, because it removes the questions about what a link may reach
- Bad, because shared instruction files linked from a dotfiles directory or imported from the home directory are common, and the report would call them broken or leave them out

### A subprocess per repository

- Good, because the operating system would enforce the limits
- Bad, because of the cost of a process per repository on every report, and a second way to run code that has to be kept working on every platform

## Links

- Refines [ADR 029](../029-instruction-files-findings-and-writes/)
- The limits themselves: [API](../../api-reference/instructions/#limits)
