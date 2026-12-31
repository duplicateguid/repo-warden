+++
title = "AI Integrations"
description = "Where Arcanum works with AI coding tools, and where each one is documented."
icon = "smart_toy"
draft = false
toc = true
weight = 280
tags = ["ai", "claude", "copilot", "familiars", "security"]
+++

Arcanum works with AI coding tools in four places. Each is optional: the rest of the dashboard and the `arc` command work without any of them.

| Integration | What it does | Needs |
|-------------|--------------|-------|
| [Familiars](#familiars) | Shows the agent sessions running on this machine and which are waiting for you | Claude Code |
| [Fix CVEs](#fix-cves) | Has the AI CLI fix the findings of a security scan and open a pull request | Claude Code or GitHub Copilot CLI |
| [Card label suggestions](#card-label-suggestions) | Asks the AI CLI for a short label for a Tarot card | Claude Code or GitHub Copilot CLI |
| [Agent sessions](#agent-sessions) | Starts the AI CLI in a terminal to work on a repository's instruction files, steered by you | Claude Code or GitHub Copilot CLI |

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

The server can start the AI CLI in a terminal in a tracked repository, with a fixed first prompt about its instruction files. You steer the session, and the agent asks for permissions as your own settings have it. The dashboard has no button for it yet.

- [Agent Session](../api-reference/websockets/#agent-session): the endpoint and the kinds of session
- [AI CLI](../configuration/ai-cli/#what-an-agent-session-in-the-terminal-runs): the exact commands

## Choosing the AI CLI

Fix CVEs, label suggestions and agent sessions use the CLI set in **Settings → General**: Claude (the default) or GitHub Copilot, each with its own model setting. An agent session uses the other CLI where only that one has a user directory, and passes no model. See [AI CLI](../configuration/ai-cli/) and [Settings](../dashboard/settings/#general).
