---
date: '2026-12-31'
title: 'Setup Installs Run by the Daemon'
draft: false
icon: "download"
description: 'Arcanum installs three parts of the setup itself. The command is built from fixed words and checked paths, a request only names a row, and what runs is what the user was shown.'
weight: 33
tags: ["architecture", "security"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-31 |

## Context and Problem Statement

The setup strip lists the tools that work on instruction files, and for each missing one a shell command to copy ([ADR 029](../029-instruction-files-findings-and-writes/)). Having Arcanum run the installers saves a trip to a terminal. But an installer changes the configuration of agents that can run commands, some of the shown commands pipe a download into a shell, and one of them runs a script out of a repository. What may the daemon run, and what decides that?

## Considered Options

1. **Run the command that the row shows**, in a shell
2. **Have the request carry the command** or its parts
3. **Build the arguments in the server**, for a few parts, beside the text that is shown
4. **Keep showing commands only**

## Decision Outcome

Chosen option: **the server builds the arguments, for three parts only**.

- **Installable are** the rung skill, the `claude-md-management` plugin, and the playbook when a checkout of it is a tracked repository. Claude Code, Copilot CLI, rung and pueue are not, and neither is a playbook that would have to be cloned: those install programs from the network, and stay commands for the user to run.
- **An installed pueue is started** in the same way. That runs no installer: the server starts [its own instance](../035-background-jobs-on-pueue/), as the first job would.
- **A request names a row, and nothing else.** The id is compared with a fixed list. It never becomes part of a path, an argument or the environment, and a body is not read.
- **The shown command is never run or parsed.** The arguments are built next to it from fixed words, the absolute paths of programs on the service's `PATH`, and the user's own directories. No shell is involved. The commands run in the home directory, where no repository's settings apply.
- **The playbook's script runs only from the playbook's own repository.** The checkout has to be tracked and its `origin` has to be one of the playbook's URLs, compared as a whole. The script cannot be a link or be reached by one inside the checkout. Python runs it isolated (`-I`), so that no module beside it or in the environment is loaded.
- **What runs is what was shown.** An install needs a preview of the same part, at most ten minutes old, and uses it up. For the playbook the preview is the output of its `--dry-run`, with the path of the script. The install holds the repository lock, compares the digest of the script with the one previewed, does the dry run again, compares the digest once more, and stops if the script or the output differs. The output is compared by a digest of all of it, although only its last 200 lines are shown, after a line that says how many are left out. A dry run that prints more than 1 MiB is refused, at the preview and at the install, rather than compared in part. So is one that ends leaving something running on its output: the output is then closed after a delay, and what was not read cannot be compared. A step of an install that does so is not refused, since its output is not compared; what it left running is stopped. The script is run by its path, so one that is replaced between the last comparison and Python opening it is not noticed.
- **One at a time, with an end.** A preview has one minute and an install five. An install can be cancelled, and ends with the server. It is run with `internal/boundedexec`, which leaves nothing running ([ADR 019](../019-bounded-subprocesses/)).
- **Success is the part being found**, not the exit code. The row is looked for again and the report is built again before the install is said to have ended. An install that is cancelled, or cut off by the server stopping, after the part is in place has succeeded.

### Positive Consequences

- No request, page or repository can choose what the daemon runs.
- A script that changed after the user saw its preview is not run, apart from the gap above.

### Negative Consequences

- The command is written twice, once to show and once to run. Tests compare the arguments with fixed expectations.
- An `origin` says where a checkout came from, not what is in it: local edits and other branches of the playbook are run as they are. The user judges the path.
- The preview itself runs the checkout's `install.py --dry-run`, before it has returned that path. So a client should show the path, which the row's `command` contains, before it asks for a preview. That a preview changes nothing holds only if the script honours `--dry-run`.
- An install that is stopped or fails half-way is not undone.
- The preview is kept by the server and not named in the request. With two windows open, a preview made in one replaces that of the other.

## Pros and Cons of the Options

### Run the shown command

- Good, because what is shown and what is run cannot differ
- Bad, because it needs a shell, and every path in it depends on its quoting

### The request carries the command

- Good, because the server needs no knowledge of the installers
- Bad, because whoever can make a request can run anything

### Commands only

- Good, because the daemon changes nothing
- Bad, because the user has to leave the page for a step that is always the same

## Links

- Refines [ADR 029](../029-instruction-files-findings-and-writes/)
- Uses the lock of [ADR 021](../021-one-lock-per-repository/)
- Routes: [API](../../api-reference/instructions/#install-a-part-of-the-setup)
