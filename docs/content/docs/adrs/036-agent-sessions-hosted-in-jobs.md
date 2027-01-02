---
date: '2027-01-01'
title: 'Agent Sessions Hosted in Jobs'
draft: false
icon: "terminal"
description: 'The process of a background job holds the terminal of an agent session and serves it on a local socket, so that the session outlives the page and the daemon.'
weight: 36
tags: ["terminal", "websocket", "pty", "jobs", "security"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2027-01-01 |

## Context and Problem Statement

An agent session in the browser terminal ended with its socket, so a reload, another page or a restart of Arcanum ended work that the user was in the middle of. What should hold the terminal, so that the user can leave it and come back?

## Considered Options

1. **The process of a background job** ([ADR 035](../035-background-jobs-on-pueue/))
2. **The daemon**, for some minutes after the page has gone
3. **A terminal multiplexer**, such as Zellij or tmux

## Decision Outcome

Chosen option: **the process of a background job**. A session held by the daemon would still end with each restart and self-update. A multiplexer is one more thing to install, and draws an interface of its own.

### How it works

- **The job is of kind `session`.** Its process starts the agent on a pseudo-terminal, from an argument list with no shell, and serves the terminal on a Unix socket in `run/` of the configuration directory, which only the user can reach. The daemon relays between that socket and the page's, and both carry the same messages. pueue's log has nothing of the terminal.
- **It ends when the agent exits or the user ends it**, never for lack of a page, and it has no time limit.
- **The job's file names the agent, the kind of session and its id**, not the prompt or a command. The process of the job looks those up itself, so the rules of [ADR 007](../007-pty-terminal-and-command-allowlist/) hold there too.
- **The last 256 KB of output are kept.** A page that attaches gets them, with the terminal modes that were set before, and without the questions that programs ask a terminal, since an answer would arrive as input. Then the terminal takes the size of the page. If it has that size already it is changed by a row and back, so that the program draws itself again.
- **One page at a time.** A second one takes the session over, and the first is told so.
- **One session in a repository, and four in all.** One more is refused, and never waits: nobody wants an agent that starts when they have gone. CVE fixes share the pueue group of agents, whose limit has room for all sessions and all fixes, so a fix never delays a session.
- **Claude Code is given a session id** that Arcanum chose, so that an ended session can be resumed in a new job. Copilot CLI sessions cannot be resumed from Arcanum.
- **The environment is that of a job**, rule J-1, with the configuration directories of Claude Code, Copilot and aqua added from the login shell. The process asks for them itself, so pueue does not store them.

Without the job runtime a session runs as before, on the page's socket, and ends with it. The shell of a repository stays on its socket in every case.

### Positive Consequences

- A session survives a reload, a closed browser and a restart or update of Arcanum.
- Sessions are in the list of jobs, and are ended as any job is.

### Negative Consequences

- An agent that is forgotten goes on, and holds one of the four places.
- The limit of one session goes by the path that a repository is tracked under. A checkout that is tracked under two paths, such as its own and one through a link, can have a session under each, and both agents then change the same files.
- What was printed before the last 256 KB cannot be shown again, and nothing is once the session has ended.
- An agent that signs in with a variable of the environment, such as an API key, does not find it in a job.
- Anyone who can open the socket can type into the session. That is the user, who can also start a shell.

## Links

- Corrects how an agent session ends: [ADR 007](../007-pty-terminal-and-command-allowlist/)
- Adds a kind of job: [ADR 035](../035-background-jobs-on-pueue/)
- [Agent Session](../../api-reference/websockets/#agent-session)
