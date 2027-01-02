+++
title = "Using the Instructions tab"
description = "See which instruction files your coding agents read, fix what is wrong with them and check what is installed."
icon = "description"
draft = false
toc = true
weight = 154
tags = ["dashboard", "familiars", "instructions", "claude", "copilot", "ai"]
+++

The **Instructions/rules** tab of [Familiars](../familiars/) lists the instruction files that Claude Code and GitHub Copilot read, for you and in each tracked repository, and says what is wrong with them. Its address is `/familiars?tab=instructions`.

Looking at these files changes nothing. You change them in your own editor, with [Open in editor](#open-in-editor), or by approving a [proposal](#reviewing-a-proposal), which the [pane beside the tables](#passes-and-fixes) makes.

The tab is part of Familiars, so it is gone when the `familiars` aspect is off. With the aspect on, the Familiars icon appears when `~/.claude` or `~/.copilot` exists, and is hidden when neither does. Without any Claude Code sessions, such as with only Copilot, the **Sessions** tab is empty.

If you open the page's address when neither directory exists, the **Sessions** and **Instructions/rules** tabs are greyed: they say so, and show the [setup strip](#setup) with the command for each tool that is missing. Install one, run it once, then select the refresh button.

## What is listed

| Where | Claude Code reads | GitHub Copilot reads |
|-------|-------------------|----------------------|
| Your own | `~/.claude/CLAUDE.md`, `~/.claude/rules/**/*.md` | `~/.copilot/copilot-instructions.md`, `~/.copilot/instructions/**/*.instructions.md` |
| A repository | `CLAUDE.md`, `.claude/CLAUDE.md`, `CLAUDE.local.md`, `.claude/rules/**/*.md` | `CLAUDE.md`, `.claude/CLAUDE.md`, `.github/copilot-instructions.md`, `.github/instructions/**/*.instructions.md`, `AGENTS.md` |

Claude Code also reads `AGENTS.md` and `.claude/AGENTS.md`, but only where no `CLAUDE.md`, `.claude/CLAUDE.md` or `CLAUDE.local.md` is in that directory or above it, or when a `CLAUDE.md` imports it or is a symbolic link to it. Files reached by an `@path` import are listed too, each under the repository its path is in, or under your own: one that a repository imports from elsewhere is not among that repository's files, though its **Tokens** count it. `CLAUDE_CONFIG_DIR` and `COPILOT_HOME` move your two directories; under the background service, [capture the environment again](../../getting-started/service/#environment-variables) after setting them.

Files in subdirectories of a repository are included. Hidden directories, other repositories, linked worktrees, and dependency and build folders such as `node_modules`, `vendor`, `target`, `dist` and `build` are not looked in. Skills, agents, hooks, MCP servers and memory files are not listed.

Each file has a **Loads** value:

| Loads | Meaning |
|-------|---------|
| Always | A session starts with it |
| For paths | It loads when the agent works on matching files: a rule with `paths`, a Copilot file with `applyTo`, or a file in a subdirectory. A Copilot file of your own or at a repository's root with `applyTo: "**"` counts as Always |
| Imported | Another file imports it |
| Local | The repository's own `CLAUDE.local.md` |

Token counts are estimates, the size in bytes divided by four. The page says "about", and the tables mark a figure with `~`.

## Reading the page

The number on the **Instructions/rules** tab is how many findings there are for the page's agent.

At the top is a filter for each kind of finding, with how many there are of each, none included: cards in the Tarot style, pills in Ledger. Select one to see only the rows with that kind, and select it again, or **All**, to see everything. The page is about one agent: the one set as **AI CLI** in **Settings → General**, or, where its directory does not exist, the one whose directory does. The large figure beside the filters says about how many tokens of your own instructions start every session of that agent, and the **Tokens** column of the repositories and **A session here starts with** in the pane are for it too. With both agents set up, the figure says which one the page is shown for, with a link to change it. Findings that concern only the other agent are left out, of the filter counts and the tab's number too.

**Your instructions** lists your own files that the page's agent reads, with `C` for Claude Code and `Co` for Copilot, and its heading counts them. Where the agent has no file of your own, a **No user instructions** row says so. A symbolic link names the directory it leads to.

With both agents set up, the files only the other one reads are under one row, **Ignored by Claude** or **Ignored by Copilot**, with their number and tokens. It is closed to begin with. Open it to list them: each says who reads it and when, such as `Copilot: always`, and shows no findings. The pane does the same for a repository's files. The row is not there while a filter is chosen.

**Repositories** lists every tracked repository, with its files, its Claude Code sessions of the last 30 days and what a session there starts with. A repository with no instruction file shows no token figure. Two such repositories are listed and the rest are one row, **more with no instruction file**: select it to list them, or choose a filter. Without Claude Code there is no sessions column.

Rows with more findings come first. A row names one kind of finding, and `+` counts those of other kinds. Select a row, or move with the arrow keys, to see its details in the pane beside the tables. In a window under 900 pixels wide the pane is below the tables. To [open a file](#the-file-dialog), select its name in **Your instructions** or in the pane. The address keeps the filter, the selected row, the open file, whether the ignored files are listed (`ignored=1`) and the open proposal (`proposal=<id>`). The browser's Back button closes an open file or proposal.

### When the list is read again

The files are read when the tab is first opened, after a scan of your repositories, after an install, when the tracked repositories change, and when you select the refresh button. **Checked** beside it says when that was. Approving or undoing a proposal reads them again, as does the end of an agent pass or of an [agent session](#working-with-an-agent), and your return to the window after [Open in editor](#open-in-editor). Editing a file any other way does not, so refresh after fixing a finding.

## Findings

| Kind | What it means | What to do |
|------|---------------|------------|
| Missing | The repository has no instruction file for any tool | Add `AGENTS.md` or `CLAUDE.md`, starting with the repositories you use most |
| Wrong tool | Claude Code ran there in the last 30 days, but only Copilot reads the repository's files. Files for Copilot code review only, with `excludeAgent: "cloud-agent"`, do not count, and the fixes leave them alone | Move the text to `AGENTS.md`, which both tools read. Where a `CLAUDE.md` or `CLAUDE.local.md` in a directory above hides it from Claude Code, also add a `CLAUDE.md` that only imports it, with `@AGENTS.md` |
| Broken | A file points at something that is not there | Fix or remove the reference |
| Drift | The repository has a Claude or Copilot file beside `AGENTS.md`, or a file for each of the two and no `AGENTS.md` | Move the text into one `AGENTS.md` and remove the other files |
| Weight | More of your own instructions start every session of a tool than your [weight budget](#weight-budget), 8,000 tokens unless you change it | Move text that applies to some files only into a rule with `paths` or a file with a narrower `applyTo`, or cut it |
| Risk | A line looks like it holds a key or token | Remove it, and replace the credential: it may already be in the repository's history |

**Broken** covers:

- a symbolic link whose target does not exist;
- an `@path` import of a file that does not exist, where the reference reads as a file rather than a handle, a package or a version, and has no emphasis or HTML attached to it ([how that is told](../../api-reference/instructions/#limits));
- in a repository, a `paths` or `applyTo` pattern that matches no file and is not the path of a directory. Here `*` stays within one directory, while Claude Code lets `*.md` match at any depth: write `**/*.md` for that;
- in a repository with a Taskfile, a `task <name>` in a code span, or in a code block of shell commands or without a language, that it does not define. A code span that changes directory with `cd`, `pushd` or `popd` is not checked, nor is anything in a code block from the line with one of those to its end.

A very large or unusual repository can reach one of the report's [limits](../../api-reference/instructions/#limits). It then gets fewer findings, and not wrong ones, with the one exception below: at most 50 broken references or risks for a file and 500 of each for a repository are shown. A repository that was not looked through in full says so under its name, except for a few limits, such as a Taskfile too large or a pattern too involved to check, an import more than four steps down, or a directory of rules outside the repository, reached by a link, with more than 10,000 entries. Rules missed in such a directory can make a repository show as **Missing** or **Wrong tool** ([why](../../api-reference/instructions/#rules-in-a-directory-outside)). Each repository has a few seconds at most, and the whole report a minute, so a repository cannot hold up the tab: when the minute is over the report shows what was finished, and every repository says that it was not looked through in full.

**Drift** looks at the root of a repository, at `AGENTS.md`, the Claude files (`CLAUDE.md` and `.claude/CLAUDE.md`) and the Copilot file (`.github/copilot-instructions.md`). It is found when:

- there is an `AGENTS.md` and also a Claude file or the Copilot file; or
- there is a Claude file and the Copilot file, and no `AGENTS.md`.

Whether the texts differ does not matter, and neither does an import between a Claude file and the Copilot file. A symbolic link and the file it leads to count as one file.

A Claude or Copilot file that only points to `AGENTS.md` is left out, since it has nothing to move and cannot go out of date. That is a file of at most 400 bytes in which every paragraph, besides headings and HTML comments, imports or has a Markdown link to the `AGENTS.md` at the root: `@AGENTS.md` or `[AGENTS.md](AGENTS.md)` in `CLAUDE.md`, and `@../AGENTS.md` or `[AGENTS.md](../AGENTS.md)` in `.claude/CLAUDE.md` or the Copilot file. A paragraph may say more around the link and run over several lines, such as `Read [AGENTS.md](AGENTS.md) before you change anything`. A line that starts with an import, a list item and a table row each count as a paragraph, so `@AGENTS.md` followed by `Use tabs.` is not a pointer. The name alone, as in "See AGENTS.md", is neither, and nor is an import or link in a code span.

`CLAUDE.local.md`, files in subdirectories, rules and `*.instructions.md` files are not looked at, and neither is a file whose content is not shown.

**Weight** counts Claude and Copilot separately. When one file makes up over a quarter of the total, a second finding names it.

### Weight budget

Set it in **Settings → General → Instruction weight budget**, or as `instructions.weight_budget_tokens` in the configuration file. It is at least 1,000. Saving it in Settings reads the list again; after an edit of the file, select the refresh button. Hover over the large figure to see the budget in use.

**Risk** looks for the well-known shapes of AWS, GitHub, GitLab, Anthropic, Slack, Google and npm credentials, other `sk-` keys and private keys. The finding names the line, never the value. It does not find every secret.

## Passes and fixes

The pane beside the tables offers what can be done about the selected file or finding. Nothing is written until you [approve it](#reviewing-a-proposal).

| Control | Where | What it does |
|---------|-------|--------------|
| **Shorten with an agent** | A file of over 500 tokens, one of your own or of a repository: beside it in the pane, and at the top of [its dialog](#the-file-dialog). Also a Weight finding that names a file | Runs an agent pass that drafts a shorter text with the same rules. The draft [waits for you](#waiting-for-you) |
| **Move into AGENTS.md** | A Wrong tool or Drift finding | Opens the diff of moving the other files' text into `AGENTS.md` and removing them |
| **Remove** | A Wrong tool or Drift finding | Opens the diff of removing the other files |

Missing, Broken and Risk findings have no such control. The two fixes need no agent, and are off for a repository that was not looked through in full, which hovering over them says. A fix never removes a link. Where Arcanum refuses a fix or a pass, such as a file it does not offer one on, the pane shows the reason.

A fix is only a preview while its diff is open: closing it without approving leaves nothing behind, and a draft that waits for the same file stays until you approve the fix.

All three are off for a repository while an [agent session](#working-with-an-agent) is open there, which hovering over them says.

Only one pass runs at a time. While it runs, the pane and the dialog of the file show the agent, the time since it started and its output, with **Cancel**. When it is done, a **Draft ready** message has **Review**. A pass that fails or is stopped stays there until you select **Dismiss**.

### Waiting for you

Above the tables, **Waiting for you** lists the agents' drafts, a change that stopped half-way (`unfinished`) and the pass that runs. **Review** selects the repository and opens [the dialog](#reviewing-a-proposal). The section is left out while there is nothing in it.

At most one draft waits for a file: a new one takes the place of the old, which stays if the pass fails. A draft is deleted when you discard it, when you approve or undo another change to its file, and when the file changes in any other way, such as in your editor, by a pull or by an agent. In the last case a line says so until you select **Dismiss**.

A draft stays while an [agent session](#working-with-an-agent) is open in its repository. Its line and its dialog say that an agent is working there, and **Approve** is off until the session ends. **Discard** stays on.

### History

Below the tables, **History** lists what was applied, the last one first. It is closed to begin with. **View** opens the diff, and **Undo** puts the old texts back, which takes the entry out of the list. An entry has no **Undo** once its files have changed, or a later change was applied to one of them: it then says `files changed since, no undo`. **Undo** is off while an agent session is open in the repository. A change that stopped half-way and that you discarded is listed as `given up`, and the dialog says where the copies of its old texts are. The section also names any entry that was deleted to make room while it could still be undone.

## Working with an agent

For work that needs judgement, the pane of a repository can open your agent in a terminal docked at the foot of the page. The agent is the one the page is shown for. There is one button, and what it says depends on the repository:

| Button | Shown when the repository has |
|---|---|
| **Draft instructions** | A Missing finding |
| **Give one shared source** | Otherwise, a Drift finding |
| **Work on these with an agent** | Otherwise, any finding |
| **Edit instructions with an agent** | Instruction files and no finding |

The server chooses the program and what it is told first, as [Agent Session](../../api-reference/websockets/#agent-session) describes. You steer the session: the agent asks for permissions as your own settings have it, and Arcanum makes no proposal and keeps no copy of what it changes. It is asked to work on a new branch, to stop only before it removes a file, and to ask you at the end whether to commit and open a pull request that is ready for review.

The session changes the files itself, so nothing else does while it is open, whether or not a page shows it:

- A draft that waits for the repository stays, unless the agent changes its file: it is then [deleted](#waiting-for-you), and a line says so.
- **Shorten with an agent**, **Move into AGENTS.md**, **Remove**, **Approve** and **Undo** are off for the repository, and say that an agent is working there. They return once it ends, and **Undo** only where the files are unchanged.
- It cannot start while a file of the repository is being shortened. Wait until that ends, or cancel it.

A file of your own that is linked into a repository follows that repository's sessions.

Once a session has ended, each finding that the repository still has says "An agent worked on this 2h ago". That can be because the agent's work is on a branch and the checkout is back on `main`. Select the line to open the session in the [Jobs tab](../jobs/), where you can resume it. The line goes when you dismiss that job, or when Arcanum [removes it](../jobs/).

The terminal shows one session at a time, under all three tabs of the Familiars page. **Hide** folds it to its header, and the session runs on.

The session runs in a [background job](../jobs/), so it goes on when you leave the page, reload it, close the browser or restart Arcanum. When you come back, the page shows the newest session that is running. If the connection is lost, the header says "reconnecting" until the terminal is attached again. A session can be shown in one window at a time: a second window takes it over, and the first offers **Show it here**.

The session ends when you select **End session** or when the agent exits. The terminal then stays until you select **Close**. **Resume** goes on with a Claude conversation that has ended; Copilot sessions cannot be resumed here. The files are read again when a session ends.

Where [jobs cannot be run](../jobs/), the header says that leaving the page ends the session. Such a session ends with **End session**, when you leave or reload the page, when the agent exits, or after 30 minutes idle. A Claude conversation can then be resumed from the Sessions tab.

## The file dialog

The dialog shows one file, read only: its tools, how it loads, its size in tokens and when it changed. **Rendered** shows the Markdown without its frontmatter, and **Source** shows the text as it is. Because the text can come from a repository, the rendered view runs no HTML, shows an image as its description instead of loading it, and links only to web addresses.

A file of over 500 tokens has **Shorten with an agent** beside [Open in editor](#open-in-editor), which starts a [pass](#passes-and-fixes).

For a symbolic link, the foot of the dialog names the file an edit changes. A very long file is cut, and the dialog says so. Some files are listed but their content is not shown, such as a link into a `.git` directory, or a file outside the repository that is not Markdown or text.

**Esc**, the close button or the browser's Back button closes the dialog.

## Reviewing a proposal

A proposal is a change to instruction files that waits for you: an agent's draft, or the preview of a fix. Its dialog opens at `/familiars?tab=instructions&proposal=<id>`. It shows why the change was proposed, what made it, and a diff of each file. Characters that cannot be seen, such as zero-width and text-direction characters, are written out as their code points, for example `U+202E`.

Before you approve, the dialog also says:

- the file that really changes, when a link leads to it, and the repository it is in;
- each line of the new text that looks like it holds a key or token;
- why a file cannot be changed.

**Approve** writes every file or none, in place, and closes the dialog. Changes in a repository are left uncommitted in its checkout. The message that confirms it has **Undo**, as has the entry in the [history](#history), where **View** also says where the old text is kept. **Discard** deletes the proposal. If the files change while the dialog is open, it says so, and **Make it again** makes a new one from the files as they are. The dialog is read again when you return to the window. **Esc**, the close button or the browser's Back button closes it.

## Open in editor

**Open in editor** in the dialog opens the file in your own editor, or for a symbolic link the file it leads to. When you return to the window, the dialog reads the file again and the findings are updated.

Set the command in **Settings → General → Editor**, or as [`editor`](../../configuration/repositories-and-sync/#editor) in the configuration file. While it is empty, Arcanum uses `$VISUAL`, then `$EDITOR`. That page describes terminal editors and the background service. The same button is on repository cards, the repository page and the Sessions tab.

## Setup

The strip at the foot of the tab shows which of the tools that work on instruction files are installed:

- Claude Code and Copilot CLI;
- [rung](https://github.com/duplicateguid/rung) and its skill;
- the rules of the [agentic-dev playbook](https://github.com/duplicateguid/agentic-dev/tree/main/playbook);
- [pueue](https://github.com/Nukesor/pueue);
- the `claude-md-management` plugin of Claude Code.

A missing one has **Install** or **Copy**.

The strip is one line, such as `Setup: 1 optional part missing · show`, when everything that the page's agent needs is in place. A part is optional when only the other agent goes without it, such as the rung skill for Copilot while the page is about Claude. Select the line to see every part, and **hide** to fold it again.

pueue runs Arcanum's [background jobs](../jobs/). Its row also says which version you have, if Arcanum cannot use that one, and whether Arcanum's own instance is ready, starts with the first job or is switched off in Settings, or why it could not be started the last time. There is nothing to start yourself.

**Copy** copies the command that installs it, and hovering over the button shows the command. Read it, run it in a terminal yourself, then refresh the tab. This is the way for Claude Code, Copilot CLI, rung and pueue, and for the playbook when it would have to be cloned first.

**Install** is offered for the rung skill, the `claude-md-management` plugin and the playbook, when a checkout of it is among your tracked repositories. It runs on this machine, as the Arcanum service:

1. The dialog shows the command. Nothing has run yet.
2. **Preview** shows the commands that will run. For the playbook it first runs the checkout's `install.py --dry-run`, and shows its output and the script's path. That dry run is code from the checkout.
3. **Install** runs them. A preview works once, for ten minutes; after that, preview again.

The dialog shows the output while the install runs. **Cancel install** stops it, and what it had done by then stays. **Close** only hides the dialog: the install goes on, and **Install** shows it again. Only one preview or install runs at a time. When it ends, the strip and the list above are read again.

[Check the Setup](../../api-reference/instructions/#check-the-setup) says how each one is detected.
