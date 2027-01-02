+++
title = "AI CLI"
description = "Which AI coding CLI Arcanum runs, and with which model."
icon = "smart_toy"
draft = false
toc = true
weight = 490
tags = ["configuration", "ai", "claude", "copilot", "security"]
+++

Arcanum runs an AI coding CLI for the **Security → Fix CVEs** workflow, the [assisted rebase](../../cli-reference/sync/#assisted-rebase) and Tarot card label suggestions. The CLI must be installed and signed in for the user the daemon runs as. Change these in **Settings → General**.

| Key | Default | Allowed values |
|-----|---------|----------------|
| `agent_cli` | `claude` | `claude`, `copilot` |
| `claude.model` | `default` | `default`, `opus`, `sonnet`, `haiku`, or a full model ID |
| `copilot.model` | `claude-opus-5` | a model ID available to your Copilot account |

An unsupported `agent_cli` falls back to `claude`. A model ID may contain letters, digits, `.`, `_` and `-`, and must start with a letter or digit; anything else is replaced by the default.

## `claude.model`

Passed to `claude --model`. `default` passes no flag, so the CLI uses the model you configured in it.

## `copilot.model`

Used when `agent_cli` is `copilot`, and passed to `copilot --model`. The Settings list comes from the installed CLI, so it shows the models your account has. If the CLI cannot be reached, a short built-in list is shown with a notice.

If the configured model is no longer offered by the CLI, Arcanum replaces it with the newest model of the same family, or another available one, saves the change and tells you in Settings.

## What Fix CVEs runs

| `agent_cli` | Command |
|-------------|---------|
| `claude` | `claude -p "<prompt>" [--model <claude.model>] --dangerously-skip-permissions` |
| `copilot` | `copilot -p "<prompt>" --model <copilot.model> --allow-all` |

**Both run unattended with every tool pre-approved.** The work happens in a dedicated git worktree, `<repo>-security-fix`, next to the repository. If something else is already at that path, Fix CVEs stops and leaves it alone.

The CLI has 15 minutes. If it takes longer, or you cancel the fix, it is asked to stop, and killed 10 seconds later if it has not. What it started in its own process group is stopped with it. Claude Code runs each of its tools in a separate session, which that does not reach: Claude Code stops its tools itself when it is asked to, but a command it leaves behind keeps running, and you have to stop it yourself. When it ends by itself, the fix goes on at once, even if it left a process running in the background, such as a development server; that process is not stopped.

## What the assisted rebase runs

With [`assisted_rebase`](../repositories-and-sync/#assisted_rebase) on, the same commands as for Fix CVEs run, with the same model settings, **unattended with every tool pre-approved**, but in your own checkout, where the rebase is stopped. The prompt tells the agent to resolve the conflicts and continue the rebase, and not to push, abort, skip or touch another ref. Nothing enforces that. It has 15 minutes, one agent runs at a time, and it is stopped as above. What it leaves running in its process group is stopped also when it ends by itself.

## What an agent session in the terminal runs

| Active tool | Command |
|-------------|---------|
| `claude` | `claude --session-id <id> "<prompt>"`, and `claude --resume <id>` to go on with one that has ended |
| `copilot` | `copilot -i "<prompt>"` |

The active tool is `agent_cli`, or the other CLI where only that one has a user directory (`~/.claude`, `~/.copilot`), as the instruction files view shows it. The session does not go through a login shell, so what only your shell's profile sets is not seen, but for [four variables](../../api-reference/websockets/#what-runs). Where background jobs cannot be run, Claude Code gets no `--session-id`.

This is an interactive session in a repository, for work on its instruction files. No tool is pre-approved and no model is passed: the CLI uses your own settings and asks you as usual. It runs in a [background job](../../dashboard/jobs/) and ends when you end it or the agent exits. Where jobs cannot be run it ends when its terminal is closed. The [API reference](../../api-reference/websockets/#agent-session) lists the kinds of session.

## What a pass on an instruction file runs

| CLI | Command |
|-----|---------|
| `claude` | `claude -p --model <model> --tools "" --disallowedTools "mcp__*" --strict-mcp-config --setting-sources "" --safe-mode --disable-slash-commands --no-session-persistence` |
| `copilot` | `copilot --model <model> --silent --no-custom-instructions --available-tools=none_such --disable-builtin-mcps --deny-tool=shell --deny-tool=write --deny-tool=read --deny-tool=url --deny-tool=memory --sync-session=off --no-auto-update --disallow-temp-dir` |

`--model` is left out for Claude Code's own default. The prompt, with the text of the file, goes to standard input. The command does not go through a shell. It runs in an empty temporary directory, for Copilot also with a temporary `COPILOT_HOME`, and with a [fixed list](../../adrs/034-background-passes-without-tools/) of environment variables. Your own settings, hooks, MCP servers and instructions do not apply, and neither does what only your shell's profile sets, such as an API key.

The [API reference](../../api-reference/instructions/#passes) says what a pass does.
