---
date: '2026-12-24'
title: 'A PTY Terminal Separate from an Allowlisted Command Runner'
draft: false
icon: "terminal"
description: 'Give the Terminal tab a real shell over a WebSocket, and run dashboard buttons through a separate allowlisted, streamed command endpoint.'
weight: 7
tags: ["terminal", "websocket", "pty", "security"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

The dashboard runs commands in two situations. In the Terminal tab a person types freely and expects prompts, colours and progress bars to work. Elsewhere, a button runs one known command and shows its output. Should both use the same mechanism?

## Considered Options

1. **Two channels**: a PTY over a WebSocket for the terminal, and an allowlisted runner that streams output for buttons
2. **A PTY for everything**
3. **Streamed output for everything**, with no interactive terminal

## Decision Outcome

Chosen option: **two channels**, because a terminal is only useful without restrictions, while a one-shot command benefits from having them.

**Terminal.** `GET /ws/terminal` starts the user's login shell in a tracked repository, on a pseudo-terminal from `creack/pty`. Binary frames carry keystrokes and output; JSON text frames carry control messages such as resize. xterm.js draws it. The shell belongs to the connection: closing the socket ends the session, and one idle for 30 minutes is closed.

Input to either is queued, so that a program that does not read cannot keep the socket's close from being seen. None of it is left out: a session with more than 4 MiB waiting is ended.

**An agent in the terminal.** `GET /ws/terminal/agent` runs the user's AI CLI (the one that is set, or the other where only that one has a user directory) on the same kind of pseudo-terminal, in place of the shell, for work on a repository's instruction files. The user steers it, so it needs a terminal and not the command runner, but unlike a shell it starts with something to do. So the server decides what that is:

- A request names a tracked repository and a kind of session. It carries no command, and an unknown kind is refused.
- The program is started from an argument list, with no shell. Its first prompt is fixed text for the kind. No text or file name of the repository, and nothing of the request, is in it.
- The first prompt is never a command of a plugin. A repository can define a command or skill of the same name, and on Claude Code 2.1.358 and Copilot CLI 1.0.125-1 the repository's text then reached the model in place of the plugin's.
- The program is looked for, and runs, with the absolute entries only of the service's `PATH` and the usual install directories, since a relative one would be looked up in the repository. No login shell runs it, so the user's profile does not apply, but for the few variables that ADR 036 names.
- No flag changes the agent's permissions: it asks as the user's settings have it. Arcanum neither proposes nor keeps a copy of what it changes.
- It runs in a background job and ends when the agent does or the user ends it, not with its socket ([ADR 036](../036-agent-sessions-hosted-in-jobs/)). Where jobs cannot be run it ends with its socket, like a shell. The instruction files are then read again.

**Command runner.** `internal/server/command_runner.go` accepts only commands, listed in `internal/jobs/command.go`, that begin with `arc`, `git`, `gol`, `kubectl` or `helm`. It rejects line breaks, chaining characters and command or process substitution. Output returns as server-sent events, with standard output and standard error labelled. Where it can, it runs the command as a [background job](../035-background-jobs-on-pueue/), whose two outputs are one. Commands that run as jobs and those that are bound to their request each have their own limit: at most 3 per repository and 10 in total.

## Consequences

### Positive

- Interactive programs work in the Terminal tab as they do in a normal terminal.
- Buttons get separate output streams and an exit code, which a PTY would merge or hide.
- A mistake in a dashboard feature cannot start an unlisted program directly through the command runner.

### Negative

- The allowlist does not limit someone who already has access: the terminal is a full shell. The protection for that is in [ADR 005](/docs/adrs/005-loopback-binding-token-and-ssh-tunnel/).
- The allowlist checks how a command begins, not its arguments, and it does not block output redirection.
- Two transports and two output components have to be maintained.
- An agent session reads a repository whose text is not to be trusted. What it may do there is up to the agent's own permission prompts and the user who answers them.
- Reloading the page ends the shell, and normally whatever was running in it. It ends an agent only where jobs cannot be run.
- The interactive terminal needs a Unix host, which includes WSL. Native Windows returns an error.
