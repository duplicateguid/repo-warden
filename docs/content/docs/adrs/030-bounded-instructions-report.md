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
- **Out of time means partial, not failed.** A repository whose listing or rules were cut short has `partial` set in the response. When the minute is over every repository has, those looked through included, since not every rule has seen them; the ones not reached are listed with no files. The dashboard says so under the repository's name. The rules that conclude from which files were listed (Missing, Wrong Tool and Drift) say nothing of a repository whose listing was cut short, and no glob or task is reported against files that were not all looked at.
- **Only the owner of a file decides what is said of it.** A repository that imports or links to a file of another repository, or of the user, follows it with its own rights and budget, and changes nothing in that file's record. It lists as its own only the files it holds. [ADR 031](../031-per-scope-view-of-instruction-files/) says how.
- **What a link leads to outside a repository has a count of its own, and marks nothing.** A directory of rules may be a link to one in the home. Its entries, work and time are counted apart, since a `partial` that depended on them would tell how many entries a directory of the repository's choice has. The alternative, to mark it and document the leak, was rejected: such a list is cut only past 10,000 entries, while the leak was open to every repository.
- **No path over 1,024 bytes is looked at.** A repository in which the report comes to one is partial. The cost of most steps grows with the length of the path, so a short limit keeps every step cheap.

### Positive Consequences

- The time one repository can take no longer depends on every rate being right.
- A report is never withheld from all repositories because of one.
- The API and the dashboard show which repositories are incomplete; before, only the server's log did. A few limits are not shown: on a single pattern or Taskfile, which cost a finding, on the depth of imports, which leaves the files further down unlisted, and on directories of rules outside the repository. The API page names them.

### Negative Consequences

- The response has two new fields, `repos[].partial` and `userPartial`.
- A repository with a path over 1,024 bytes, outside the directories that are not looked in, is always partial.
- The clock is read between steps, so one file-system call that hangs is not interrupted.
- A rule past a limit in a directory outside the repository is missing without a sign, and a repository with no other instruction file is then said to have none.
- A partial report is cached like a full one, until the next scan or refresh.
- Several repositories that each use all of their time can still use up the minute; the whole report is then partial.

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
- Refined by [ADR 031](../031-per-scope-view-of-instruction-files/)
- The limits themselves: [API](../../api-reference/instructions/#limits)
