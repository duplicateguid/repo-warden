---
title: "Familiars"
description: "Live agent sessions, the worktrees they are in, and which of them need you."
icon: "pets"
draft: false
toc: true
weight: 5
tags: ["familiars", "worktrees", "sessions", "aspect"]
keywords: ["familiar", "agent session", "claude code", "worktree state", "summons", "prune"]
---

**Familiars** shows the agent sessions running on this machine, the worktree each one is in, and which of them are waiting for you. It covers Claude Code sessions only.

| Term | Meaning |
|------|---------|
| Familiar | One live agent session |
| Summons | The agent sessions that are waiting for you |
| Unattached | A live session whose directory is in no tracked repository |

Familiars is a core [aspect](../aspects/): it is enabled by default and cannot be removed, but you can [turn it off](#turning-familiars-off).

## Using Familiars

There is nothing to install: Familiars ships with Arcanum and is on by default.

1. Have Claude Code or Copilot set up on the same machine. The Familiars icon appears in the dock when `~/.claude` or `~/.copilot` exists, or the directory that `CLAUDE_CONFIG_DIR` or `COPILOT_HOME` names instead. Sessions are listed once Claude Code's [session registry](#where-the-sessions-come-from) exists.
2. Select the icon, or open `/familiars`. The count of waiting sessions in the header opens the same page.
3. Select a row to see its details, and use **Open**, **Open terminal**, **Open in editor**, **Copy path** or **Remove** there.

The [dashboard guide](../../dashboard/familiars/) walks through the page. The rest of this page is the reference.

## Turning Familiars off

Disable the `familiars` aspect in the [Codex](../codex/) or from the command line:

```bash
arc aspect disable familiars
arc aspect enable familiars
```

The daemon does not need a restart. A change made in the Codex applies at once. One made from the command line applies within [`familiar_poll_interval`](../../configuration/worktrees-and-familiars/#familiar_poll_interval) seconds; reload an open dashboard to see it.

While it is off:

| Goes | Stays |
|------|-------|
| The Familiars icon and page. A link to `/familiars` shows Repositories | A [plain count of worktrees](#worktrees-on-a-repository-page) on a repository page |
| The Summons count and `session_waiting` notifications | The states git alone decides: at risk, parked, landed and orphaned |
| Sessions, session states, and every way to open or remove a worktree in the dashboard | [`worktree_auto_prune`](../../configuration/worktrees-and-familiars/#worktree_auto_prune) and the worktree endpoints of the [API](../../api-reference/) |
| Session states on the repository card's worktree chip | The chip's count and git state |

The daemon stops polling the session registry, and nothing is resumed. **Remove and prune are still protected:** they read the registry when you use them, and keep a worktree that has a live session. Removing such a worktree is refused with the reason.

## The Familiars page

The page has two tabs. **Sessions** is described below. **Instructions/rules** is about the instruction files that Claude Code and GitHub Copilot read: it says about how many tokens of your own instructions start every Claude session, and filters what is wrong with the files by [finding](../../api-reference/instructions/). When neither `~/.claude` nor `~/.copilot` exists, both tabs are greyed out and say so.

A file name opens the file in a read-only dialog, rendered or as its source, with **Open in editor**; after that, returning to the window reads the file again. Because the text comes from repositories, the rendered view runs no HTML, shows an image as its description instead of loading it, and links only to web addresses. **Esc** or the close button closes it.

The page is one table of every session and every linked worktree across the tracked repositories, with the details of the selected row always shown beside it. Sessions that share a worktree have one row each. Unattached sessions form the last group, except when the rows are grouped by lineage.

![The Familiars page grouped by lineage: the table on the left and the details of the selected row on the right](../../../screenshots/familiars.jpg)

| Column | Content |
|--------|---------|
| Glyph | The [state](#worktree-states), named in its tooltip |
| Familiar | The session's name, or the worktree's branch, with the branch or path below. Beside the name are the [marks](#marks-beside-the-name) |
| Repository | The tracked repository |
| Why | On a wide page only: what the session waits for or is doing, or why the worktree is in its state |
| In state | Time since the session's status changed, or since the last commit without a session |
| PR | The branch's pull request, from your cached list of open pull requests |

- **Why** appears, and the details pane is broader, when the page is at least 1200 pixels wide: with the default workspace width, a window about 1420 pixels wide or more. With the Compact workspace width the page never gets that wide.
- The filters above the table show one state at a time, with a count for each: small cards in the Tarot skin, pills in the Ledger skin. Selecting the chosen state again shows every state. The search box filters by name, repository, branch or path.
- **Group by** arranges the rows by [lineage](#lineage) (the default), state, repository or origin.
- At the right of the filters, **Sessions checked** and **worktrees read** say how old the data is. Hover a time to see it exactly. Sessions are checked every [`familiar_poll_interval`](../../configuration/worktrees-and-familiars/#familiar_poll_interval) seconds, and the open page re-reads them every 10 seconds. The worktree time is that of the oldest read among the tracked repositories.
- The refresh button beside them checks the sessions and lists the worktrees of every tracked repository again. It runs local git only and fetches nothing. A failure is reported in a notice.

### Marks beside the name

| Mark | Meaning |
|------|---------|
| Screen icon | A session of the Claude desktop app |
| Prompt icon | A session in a terminal |
| `↑4 ↓2` | Commits ahead of and behind the upstream; not shown when level with it |
| Red `±3` | Uncommitted files, untracked ones included |

A long name is cut to make room for its marks, but not to a few characters: where the column is too narrow, the commit counts are left out first, then the session icon. The details pane shows both, and screen readers still read them. The uncommitted mark always stays. In a narrow column the lineage lines and their collapse buttons also narrow.

The glyph of a row that **needs you** sends out a slow ring, and that of an **active** one fades slowly. No other state moves, and nothing moves when your system asks for reduced motion.

### The selected row

Exactly one row is always selected. When the page opens, and when the selected row goes away or is filtered out, it is the most urgent row: by state, then the longest in that state.

| Input | What it does |
|-------|--------------|
| Click | Selects the row |
| Up and Down arrows | Move the selection while a row has the keyboard focus. **Tab** reaches the selected row |
| Double-click or **Enter** | Does what [**Open**](#opening-a-session) does, for a row with a session |

A row you select is put in the address, so a [link](#links-to-the-page) can name it.

The details pane shows these parts, leaving out what there is nothing to say of:

| Part | Content |
|------|---------|
| Heading | Name, state and the time in it, repository |
| Actions | **Open**, **Open terminal**, **Open in editor**, **Copy path** and **Remove**. One that cannot be used is greyed out, and its tooltip says why |
| Session | Where it runs, what it is waiting for and since when, the session that started it, and when it started |
| Worktree | Branch, path (cut from the start when it does not fit), commits against the upstream, uncommitted files and the last commit |
| Pull request | Number, title, checks and review, where your cached pull request list has them |
| Clean-up | Whether [Clean up](#cleaning-up-every-repository) would remove the worktree, or why it is kept |

![The same page in the Ledger skin](../../../screenshots/familiars-ledger.jpg)

### Links to the page

The address of the page holds its filters, so that a view can be linked to and survives a reload. Every parameter is optional, their order does not matter, and an unknown value is ignored. Changing a filter replaces the history entry, so Back leaves the page.

| Parameter | Value | Effect |
|-----------|-------|--------|
| `state` | A [worktree state](#worktree-states), such as `needs-you` | Shows that state only |
| `repo` | A repository id | Shows that repository only. A chip beside the filters names it and removes the filter; an id that matches no repository shows the id and an empty table |
| `group` | `lineage` (default), `state`, `repo` or `origin` | Sets **Group by** |
| `q` | Search text | Fills the search box |
| `row` | A row id, as in the [API](../../api-reference/) | Names the selected row |

For example, `/familiars?repo=<id>&state=landed` shows one repository's landed worktrees.

### Selecting several rows

Several worktrees can be removed at once. A line under the column headings says how to select them.

| Input | What it does |
|-------|--------------|
| Ctrl-click (Cmd-click on macOS) | Adds a row to the selection, or takes it out |
| Shift-click | Selects the rows from the last selected one to this one |
| Space | Adds or takes out the focused row. The arrow keys then move without changing the selection |
| Escape, or a plain click | Returns to one row. The next Escape goes to Repositories, as on any page |

Only a linked worktree without a live session can be added. Hover the name of another row to see why it cannot. A row that a session moves into, or that a filter or a collapsed tree hides, leaves the selection.

With two or more rows selected, the pane beside the table lists them in place of the details, with these buttons:

- **Remove N** removes the worktrees after you confirm. Those with uncommitted changes, conflicts or a lock are not removed.
- **Force remove N** appears when a selected worktree needs it. It discards that work, and removes a locked worktree despite its lock.

The worktrees of each repository are removed one at a time and branches are kept. Those that could not be removed stay selected, to be retried or forced. The address of the page holds one selected row, never a selection of several.

### Lineage

A session can start another session, and a session's subagents can each work in a worktree of their own. Where Claude records it, Familiars shows which row started which.

**Group by: Lineage** draws this as trees. Each row is indented under the row that started it, with a line connecting them, also when it is in another repository. Its second line then says **parent in** and that repository's name.

- A parent shows, on the line under its name, the most urgent state among all the rows under it, such as **1 needs you**.
- The button beside a parent's name collapses it. The row keeps that state and says how many rows are hidden.
- With a state or repository filter or a search, the rows above a matching row stay in place, faded, also when they are in another repository. A heading counts them apart, as in **1 tree, 2 rows + 1 faded**, so the rows of all headings add up to the count on the state filter. Rows in a collapsed tree are counted too.
- Trees are under **Started by a session**. Rows whose parent is no longer listed are under **Started by** and its name, with the rows under them. Rows with no known parent and nothing under them are under **No known parent**.
- While no row has a listed or named parent, the rows are one list without groups.

Under the other groupings the line under a name says **started by** or **subagent of** with the parent's name. Selecting the name selects the parent's row. It is plain text when that row is filtered out, or when the parent is no longer listed. Collapsing a parent over the selected row selects the parent.

Lineage between sessions is known only for sessions of the Claude desktop app. A parent that has ended is named by its title in that app. Without a title, it is named only if Arcanum saw it run since it started. Lineage is read from files that are **not a documented interface**, so a Claude release can stop it being recorded. Rows then show no parent.

The same states appear in two other places. A [repository page](#worktrees-on-a-repository-page) counts its worktrees by state. The worktree chip on a repository card shows the number of linked worktrees and the glyph of the most urgent state among them.

## Actions

The actions of a row are in its [details](#the-selected-row).

| Action | Offered on | What it does |
|--------|------------|--------------|
| Open terminal | A worktree in a tracked repository | Opens a window of the configured [terminal emulator](../../configuration/) in it |
| Open in editor | A worktree in a tracked repository | Opens it in your [editor](../../configuration/repositories-and-sync/#editor) |
| Open | A row with a session | Opens the session, in one of the ways described [below](#opening-a-session) |
| Copy path | A row with a worktree or a session directory | Copies the path to the clipboard |
| Remove | A linked worktree without a session | Removes the worktree after you confirm, with force if it is locked or has uncommitted changes. The branch is kept. Arcanum refuses, with or without force, if a session is live in the worktree by then, or if the sessions cannot all be read |
| Prune | A repository | Removes its landed and orphaned worktrees. Parked ones are [kept](#parked-worktrees-with-nothing-to-lose) |
| [Clean up](#cleaning-up-every-repository) | The Familiars header | Removes the landed and orphaned worktrees of every repository |

### Opening a session

Every session has one **Open** button. What it does depends on where the session runs, and its tooltip says which.

| Session | What **Open** does |
|---------|--------------------|
| In the Claude desktop app | Follows a `claude://` link that opens the Claude app. Your browser may ask for permission first |
| In a terminal, and still running | Says where it is running: its process id and directory. Arcanum cannot bring that window forward, and does not start a second process on a running session |
| In a terminal, and ended since the page was loaded | Opens a terminal window in the session's directory that runs `claude --resume <id>` |

A listed terminal session was running when the page was loaded, so its tooltip reads **Show where it is running**. After a window has been opened for a session, Arcanum refuses to open another for about 30 seconds.

If no terminal window can be opened, the command to resume is copied to the clipboard instead. A path with characters that are unsafe to paste into a shell gets no command to copy. Arcanum then tells you to open a terminal there and resume by hand.

### Cleaning up every repository

**Clean up (N)**, beside the refresh button in the Familiars header, is shown in every grouping. N counts the landed and orphaned worktrees of all repositories that a prune would remove, whatever the search and state filter show. One that [something keeps](#what-prune-keeps), such as a lock, is not counted, and its details say why. With a [`repo` filter](#links-to-the-page) on, the button reads **Clean up <repository> (N)**, and N and the run cover that repository only. When N is 0 but there are parked worktrees with [nothing to lose](#parked-worktrees-with-nothing-to-lose), the button reads **Clean up (N parked)** (or **Clean up <repository> (N parked)**). It is hidden when there is neither.

It asks once, listing the count for each repository and warning that git-ignored files are deleted too. The box **Also remove N parked worktrees with nothing to lose (clean, with nothing unpushed)** is unticked each time, and is offered only when there are such worktrees. Ticking it adds them, and their repositories, to the run. With only parked ones there is no box: the dialog lists them and says what it removes, and confirming removes them.

Each listed repository is then pruned in turn, by the [same rules](#what-prune-keeps) as below. At the end Arcanum says how many worktrees it removed and how many it kept, with the reason for each kept one. A repository that fails is named there, and the others are still cleaned up.

### One repository at a time

Group by repository to get a **Prune** button in each repository's heading, or follow the clean-up link on a [repository page](#worktrees-on-a-repository-page) to clean up that repository alone.

{{< notice warning >}}
Removing a worktree, by hand or by prune, **also deletes its git-ignored files**, such as `.env` files and build output. Ignored files do not make a worktree count as having uncommitted work.
{{< /notice >}}

The Familiars page can [remove several selected worktrees](#selecting-several-rows) at once. A worktree with a live session cannot be selected, and Arcanum refuses to remove one that a session has since moved into.

To prune after every scheduled sync and `arc sync`, turn on [`worktree_auto_prune`](../../configuration/worktrees-and-familiars/#worktree_auto_prune).

### What prune keeps

Prune removes only landed and orphaned worktrees (and, when the request asks, parked ones with [nothing to lose](#parked-worktrees-with-nothing-to-lose)), never with force, and never the main checkout. It reports how many it removed and how many it skipped. It keeps a worktree when:

- a live session is in it, or any live session has an unknown directory;
- it is a Claude subagent worktree (`agent-*` directly under the main checkout's `.claude/worktrees`) and a session is live in any worktree of the repository, the main checkout included;
- it is locked. The security fix job locks its worktree while it works there and releases that lock when the run ends or fails. A lock you set yourself is never removed;
- it has uncommitted changes, untracked files or conflicts;
- another worktree of the repository, another tracked repository or one of that repository's worktrees is inside it;
- its directory exists but git no longer recognises it as a worktree, for example because its `.git` file was deleted. Run `git worktree prune` in the repository to drop the entry and keep the directory;
- git refuses to remove it, for example because it changed after it was listed;
- it is being synced. A removal waits while another worktree of the repository is being synced.

A repository that Arcanum does not track, in an ignored directory of a worktree, is **not** detected and is deleted with the worktree.

Nothing is removed when the worktrees of another tracked repository cannot be listed, since one of them may be inside a worktree that would go. The message names that repository.

The worktrees and sessions are read again before each removal. A worktree that no longer qualifies, for example because a commit was made in it or a session has moved into it, is skipped. If the sessions can no longer all be read, every worktree not yet removed is skipped.

## Worktree states

Each linked worktree has one of seven states, listed here from most to least urgent. The same order sorts the tables and picks the state shown for a repository.

| State | Meaning |
|-------|---------|
| Needs you | A session in it is waiting for you |
| Active | A session in it is busy |
| Resting | A session in it is idle |
| At risk | Unfinished work, no session, and the last commit is `worktree_stale_after_days` (default 7) or more old |
| Parked | No session, and nothing that puts it in another state. A [new worktree with no commits](#new-worktrees-with-no-commits) is parked |
| Landed | No session, nothing uncommitted, its commit is already in the default branch, and it is not [new](#new-worktrees-with-no-commits) |
| Orphaned | No session, and its directory is gone, git no longer recognises it, or its upstream branch was deleted |

**Unfinished work** means uncommitted or untracked files, conflicts, or commits that are not pushed. Untracked files count whatever `status.showUntrackedFiles` is set to. Ignored files do not count.

With live sessions, the most urgent session decides the state. Without one, the first rule that matches applies:

1. The directory is gone, or git no longer recognises it as a worktree: **orphaned**.
2. There are uncommitted changes or conflicts: **at risk** or **parked**, by the age of the last commit.
3. It is [new, with no commits](#new-worktrees-with-no-commits): **parked**.
4. The commit is in the default branch: **landed**.
5. The upstream branch was deleted: **orphaned**.
6. There are unpushed commits: **at risk** or **parked**, by age.
7. Otherwise: **parked**.

Some results may be unexpected:

- The age is that of the last commit, not of the latest edit. Uncommitted work on an old commit is at risk straight away.
- A squash-merged or rebase-merged branch is not landed. It becomes orphaned once its remote branch is deleted and a pruning fetch has run, even if it has later commits that were never pushed. The branch and its commits are kept when the worktree is removed.

The main checkout has a state only while a session is in it. A session is placed in the deepest worktree that contains its directory.

### New worktrees with no commits

A worktree that was made and not yet committed to reads **No commits yet** and is parked, although its commit is already in the default branch. Neither Prune nor the automatic clean-up removes it. [Clean up](#cleaning-up-every-repository) does when its box for parked worktrees is ticked. Removing it loses no commit, but still deletes its [git-ignored files](#one-repository-at-a-time).

Arcanum treats a worktree as new when all of these hold:

- it is not the main checkout, and has nothing uncommitted;
- its commit is in the default branch;
- the branch's reflog has one entry, its creation;
- the branch's upstream is not the branch of the same name on a remote. An upstream of `origin/main`, as `git worktree add -b <branch> <path> origin/main` sets, does not count.

Otherwise the other rules apply, so it can be landed: for example a detached worktree, one whose reflog is missing or turned off, a checkout of an existing branch that tracks its remote copy, or a branch that was since reset, rebased or pulled.

### Parked worktrees with nothing to lose

A parked worktree reads **Nothing to lose** when removing it loses no work: it is clean (no modified, staged, untracked or conflicted files), its branch has an upstream and is not ahead of it and no commit is missing from every remote (a [new worktree](#new-worktrees-with-no-commits) needs neither, having no commits of its own), it is not locked, no other worktree or tracked repository is inside it, and no live session is in it. It is typically a branch with an open pull request, or paused work. It stays parked, and neither Prune nor the automatic clean-up removes it. [Clean up](#cleaning-up-every-repository) does when its box is ticked, as does a prune request that sets [`includeParked`](../../api-reference/).

The Familiars page says so in the **Why** column and in the row's details.

Git details are cached. They are read again when the repositories are listed or refreshed and when you select the refresh button on the Familiars page. Those of one repository are also read again when a session starts, ends or changes directory in it, and after one of its worktrees is removed or pruned.

## Worktrees on a repository page

The **Overview** tab of a repository summarises its worktrees. They are managed on the Familiars page.

| Part | Content |
|------|---------|
| **Worktrees · N** | The number of linked worktrees |
| State chips | One for each state present, with its count. It opens Familiars on this repository and that state, grouped by state. The counts are those of the Familiars rows, so two sessions in one worktree count twice, and a session in the main checkout counts too. When the chips add up to a different number from **Worktrees · N**, they are labelled with it, such as "10 rows in Familiars" |
| Line below | The number of live sessions, and how many worktrees [Clean up](#cleaning-up-every-repository) would remove: the landed and orphaned ones or, when there are none, the parked ones with nothing to lose. The latter opens Familiars on this repository, grouped by state, so that worktrees in the same state are together |
| **Open in Familiars** | Opens Familiars on this repository |

With Familiars [turned off](#turning-familiars-off), the page only counts the linked worktrees that have uncommitted changes, have no commits yet, are merged, have a remote branch that is gone, or none of these, and links to the Familiars entry in the Codex. On a machine without a session registry it shows the same counts. A repository with no worktrees has no summary.

## Summons

While any session is waiting, the header shows how many, on every page. Selecting the count opens Familiars filtered to **Needs you** and grouped by state. The count is hidden at zero.

A `session_waiting` notification is also sent each time a session starts waiting. It is titled with the session's name, carries what the session is waiting for, and opens Familiars.

- It belongs to the **System** notification category, so that category's settings apply, including the desktop setting (off by default).
- It is never held for a digest, and its toast is never collapsed into an earlier one.
- Sessions already waiting when the daemon starts are not announced. They still count in the Summons.

The daemon reads the registry every [`familiar_poll_interval`](../../configuration/worktrees-and-familiars/#familiar_poll_interval) seconds (default 3).

## Where the sessions come from

Arcanum reads the session registry that Claude Code keeps in `~/.claude/sessions`, one `<pid>.json` file per running process.

{{< notice warning >}}
The session registry is **not a documented Claude Code interface**. A Claude Code release can change or remove it, and Familiars then shows less than is really running.
{{< /notice >}}

A file counts only while its process is running. On Linux the process start time must match the recorded one too, so that a reused process id is not taken for a session. On macOS only the process id is checked.

| Situation | What happens |
|-----------|--------------|
| The directory does not exist | The Sessions tab says that no registry was found. There are no notifications and no Summons count, and worktrees are classified as if no session were running. **A prune is then not protected by sessions.** |
| The directory cannot be read | The sessions are unknown, not absent. Worktree lists come without states, and prune removes nothing. The Familiars page reports the error when no earlier sessions are known |
| A file cannot be read or understood | That session is missing from the list, and prune removes nothing until the file is repaired or deleted |
| A session has a status Arcanum does not know | It is shown as resting |

## Configuration

| Setting | Default | Purpose |
|---------|---------|---------|
| [`worktree_stale_after_days`](../../configuration/worktrees-and-familiars/#worktree_stale_after_days) | `7` | Age of the last commit at which unfinished work is at risk |
| [`familiar_poll_interval`](../../configuration/worktrees-and-familiars/#familiar_poll_interval) | `3` | Seconds between reads of the session registry |

The endpoints are listed in the [API Reference](../../api-reference/).
