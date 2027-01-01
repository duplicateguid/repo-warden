---
date: '2026-12-31'
title: 'Background Passes Without Tools'
draft: false
icon: "compress"
description: 'An agent that works on an instruction file in the background gets its text on standard input, has no tools and nothing of the user''s setup, and can only answer with a proposal.'
weight: 34
tags: ["architecture", "security", "ai"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-31 |

## Context and Problem Statement

[ADR 029](../029-instruction-files-findings-and-writes/) lets a model propose changes to instruction files. The first such pass makes one file shorter. It runs with nobody watching, and the file's text can come from a repository that is not to be trusted: it may tell the agent to read, send or change something else. No flag makes a model ignore that. What may an agent be given in such a pass?

## Considered Options

1. **An agent in the repository** with its usual tools, told to change only the one file
2. **An agent with reading tools only**
3. **An agent with no tools**, given the text and asked for a new one
4. **A call to a model's API** from Arcanum itself

## Decision Outcome

Chosen option: **an agent with no tools**, in `internal/instructions/pass`. Work that needs to look around a repository is an agent session in a terminal, which the user steers ([ADR 007](../007-pty-terminal-and-command-allowlist/)). Six rules hold, each with tests of its name.

- **A-1, the agent never writes.** It has no tool to write, edit or run anything. Its answer is taken from between two marked lines and becomes a proposal, which the user approves or not ([ADR 032](../032-writing-approved-instruction-files/)). An answer without them, one that is not shorter, and a file that changed meanwhile are errors. The frontmatter is not sent, and is put back as it was, since it says when the file loads. An answer that would add or change frontmatter is an error. Claude Code reads more as frontmatter than Arcanum does, so where the file has none, an answer whose first visible characters are `---` is an error, and a file that starts so gets no pass. Nor does a file whose frontmatter has `---` inside a line, where Claude Code would end it. An answer whose first and last lines are code fences is an error too, unless the file's are.
- **A-2, no network.** No tool that fetches or searches, and no MCP server. The CLI still reaches its own model.
- **A-3, the file's text is data.** The instructions are Arcanum's own text, never a command or skill, which a repository could define too. The file's text follows them between two lines with a random number that it does not contain. Only text that the report serves is sent, and none of a file that is cut at 256 KB or that no proposal may change. The prompt goes to standard input: Linux limits one argument to 128 KiB.
- **A-4, single files only.**
- **A-5, bounded.** One pass at a time for the whole server, ten minutes, and limits for the prompt, the answer and the output that is kept. It can be cancelled, which ends the CLI and what it started in its session ([ADR 019](../019-bounded-subprocesses/)); a child that starts a session of its own (`setsid`) survives. The model is the configured one: the CLI is not first asked which models there are, which would run outside the limit of time. The output is in memory only, and is dropped with the proposal.
- **A-6, nothing is sent without a click.** Only a request for one file starts a pass.

**The flags are not enough.** Both CLIs also take instructions, hooks and servers from the directory they run in, the user's own directory and the environment. So:

- The CLI runs in an empty private directory, which is removed afterwards.
- Claude Code gets `CLAUDE_CODE_DISABLE_ATTACHMENTS=1`. Without it, `@` and a path in the prompt are replaced by that file's content, even with no tools.
- Copilot gets a private `COPILOT_HOME`, since it contacts the MCP servers configured in the user's own even when it has no tools. All it holds is who is signed in (host and login, no token), so that Copilot finds the token in the system's keyring. `COPILOT_ALLOW_PROCESS_SPAWN=0` and `COPILOT_ALLOW_ALL=false` are set.
- The environment is a fixed list of variables: what a program needs to run and reach the network, how the user signs in, and the switches that turn telemetry, error reports and updates off. Some of the others would undo the flags. `CLAUDE_CODE_EXTRA_BODY` can add tools to a request, `COPILOT_CUSTOM_INSTRUCTIONS_DIRS` and `COPILOT_SKILLS_DIRS` add instructions, `NODE_OPTIONS` and `BUN_OPTIONS` load code, and the `OTEL_` ones can send prompts elsewhere.

### Positive Consequences

- The worst a hostile file can do is to get a bad proposal, which the user sees as a diff.
- A CLI too old for one of the flags refuses to start, rather than running without it.

### Negative Consequences

- The agent cannot check whether what the file says is true, or read what it refers to.
- Nothing but the user's review finds a rule that the shorter text lost or changed.
- A sign-in that depends on what is left out does not work: a key that only the shell's profile exports or a helper in Claude Code's settings supplies, or a Copilot token stored as plain text in its config. The CLI then says so in the output.
- Settings that an administrator manages for the machine still apply, hooks included. The CLIs have no switch for those.
- The list of variables has to follow what the CLIs add.

## Pros and Cons of the Options

### The usual tools

- Good, because the agent can check the text against the repository
- Bad, because a hostile text then has an agent with tools and nobody watching

### Reading tools only

- Good, because nothing is changed
- Bad, because whatever the agent can read can end up in the proposal, and so in a repository

### A call to the API

- Good, because nothing of a CLI has to be switched off
- Bad, because Arcanum would need a key of its own, and the user already has a CLI that is signed in

## Links

- Refines [ADR 029](../029-instruction-files-findings-and-writes/)
- Hands its result to [ADR 032](../032-writing-approved-instruction-files/)
- Routes: [API](../../api-reference/instructions/#passes)
