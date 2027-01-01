+++
title = "AI Integrations"
description = "Where Arcanum works with AI coding tools, and where each one is documented."
icon = "smart_toy"
draft = false
toc = true
weight = 280
tags = ["ai", "claude", "copilot", "familiars", "security"]
+++

Arcanum works with AI coding tools in five places. Each is optional: the rest of the dashboard and the `arc` command work without any of them.

| Integration | What it does | Needs |
|-------------|--------------|-------|
| [Familiars](#familiars) | Shows the agent sessions running on this machine and which are waiting for you | Claude Code |
| [Fix CVEs](#fix-cves) | Has the AI CLI fix the findings of a security scan and open a pull request | Claude Code or GitHub Copilot CLI |
| [Card label suggestions](#card-label-suggestions) | Asks the AI CLI for a short label for a Tarot card | Claude Code or GitHub Copilot CLI |
| [Agent sessions](#agent-sessions) | Starts the AI CLI in a terminal to work on a repository's instruction files, steered by you | Claude Code or GitHub Copilot CLI |
| [Shorter instruction files](#shorter-instruction-files) | Asks the AI CLI for a shorter text of one instruction file, as a proposal | Claude Code or GitHub Copilot CLI |

Arcanum calls no AI service itself. It reads the session files Claude Code writes, and it runs the CLI you have installed and signed in to, as the user the daemon runs as.

## Familiars

Familiars lists every live Claude Code session, the worktree it is in and its state, and counts the ones waiting for you (the Summons) in the top bar. It reads Claude Code's session registry and starts no session of its own. It is on by default and can be turned off.

- [Using Familiars](../dashboard/familiars/): find the sessions that need you and tidy up finished worktrees
- [Familiars reference](../plugins/familiars/): states, which sessions are seen, and turning it off
- [Worktrees and Familiars settings](../configuration/worktrees-and-familiars/): how often sessions are read
- [Notifications](../configuration/notifications/): being told when a session is waiting
- [Familiars API](../api-reference/familiars/)

## Fix CVEs

After a security scan of a repository, select findings and choose **Fix N CVEs**. The AI CLI works in a dedicated worktree, applies and verifies fixes, pushes them and opens a pull request. It runs unattended with every tool pre-approved, so read [what it runs](../configuration/ai-cli/#what-fix-cves-runs) before using it.

- [Security scan and Fix CVEs](../dashboard/repository-detail/#security): running a scan and starting a fix
- [AI CLI](../configuration/ai-cli/): which CLI and model are used, and the exact commands
- [Security API](../api-reference/security/)

## Card label suggestions

With the Tarot skin, **Suggest** asks the AI CLI for a label of one to five words for a repository's card. The CLI gets the repository's name, its top-level file names and the start of its README, and runs with no tools. Nothing is requested until you press a Suggest button.

- [Card styles and labels](../dashboard/repositories/#card-styles-and-labels): where labels show and how to suggest them
- [Appearance](../configuration/appearance/): the label settings and the order they apply in
- [AI CLI](../configuration/ai-cli/): which CLI and model are used

## Agent sessions

The server can start the AI CLI in a terminal in a tracked repository, with a fixed first prompt about its instruction files. You steer the session, and the agent asks for permissions as your own settings have it. The buttons are in the pane of a repository on the [Instructions/rules tab](../dashboard/instructions/#working-with-an-agent).

- [Agent Session](../api-reference/websockets/#agent-session): the endpoint and the kinds of session
- [AI CLI](../configuration/ai-cli/#what-an-agent-session-in-the-terminal-runs): the exact commands

## Shorter instruction files

The server can ask the AI CLI to shorten one instruction file and keep its rules. The CLI gets the text of that file and nothing else of yours, and runs with no tools. What it answers is a proposal: the file changes only when you approve it. Nothing is sent until you ask for it, one file at a time. You ask for it from the [pane of the Instructions/rules tab](../dashboard/instructions/#passes-and-fixes).

- [Passes](../api-reference/instructions/#passes): the endpoints
- [AI CLI](../configuration/ai-cli/#what-a-pass-on-an-instruction-file-runs): the exact commands
- [ADR 034](../adrs/034-background-passes-without-tools/): what keeps a hostile file from doing harm

## Choosing the AI CLI

Fix CVEs, label suggestions and agent sessions use the CLI set in **Settings → General**: Claude (the default) or GitHub Copilot, each with its own model setting. An agent session uses the other CLI where only that one has a user directory, and passes no model. A pass on an instruction file goes to the CLI of the tool that reads the file, with that CLI's model. See [AI CLI](../configuration/ai-cli/) and [Settings](../dashboard/settings/#general).
