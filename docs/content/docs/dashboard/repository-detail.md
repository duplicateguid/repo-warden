+++
title = "Repository Page"
description = "One repository: overview, terminal, golem, security and achievements."
icon = "article"
draft = false
toc = true
weight = 152
tags = ["dashboard", "repositories", "terminal", "security", "worktrees", "golem"]
+++

The repository page collects everything about one repository. Select a card in [Repositories](../repositories/) to open it. Return with the back arrow, the browser's Back button or `Esc`.

The page has a rail of tabs. The **Golem** tab is shown for repositories built with golem, and **Achievements** also needs the [achievements aspect](../achievements/). The address keeps the tab (`?tab=security`), so you can link to one.

## Overview

![The Overview tab of a repository page, with its status, quick actions and worktree summary](../../../screenshots/repo-detail.jpg)

The tab shows the branch (linked to the web when the remote is known), status, version, last commit, last pull, path with a copy button, and the ahead, behind and uncommitted counts. **Pull** and **Sync** are quick actions that do the same as on the [card](../repositories/#card-actions), and are unavailable while an action is running on the repository.

A repository that [cannot be synced](../repositories/#a-repository-that-cannot-be-synced) shows why at the top, with the full explanation and up to 10 of the files.

For a golem repository it also shows statistics of the golem runs saved on this machine, for 7 days, 30 days (the default) or all time.

### Card label

With the Tarot card style, type a label and select **Save**, or **Clear** to remove it. **Suggest** asks the AI CLI for one. The page says which label the card is showing. See [Card styles and labels](../repositories/#card-styles-and-labels).

### Worktrees

A repository with linked worktrees lists how many there are, one chip for each state, the live sessions, and how many worktrees can be cleaned up. The chips count Familiars rows, and say how many when that differs from the worktree count. Each chip, and **Open in Familiars**, opens [Familiars](../familiars/) filtered to this repository.

With Familiars turned off, you get plain counts and worktrees cannot be managed here. Turn the aspect on in the [Codex](../codex/).

## Terminal

![The Terminal tab: a shell running in the repository's directory](../../../screenshots/repo-terminal.jpg)

A shell in the repository's directory, in the dashboard. It runs `$SHELL -l` (or `/bin/bash` when `SHELL` is unset) with the daemon's environment. It is not available in a native Windows build; use WSL. It shows **Connected** or **Disconnected**, makes web addresses clickable and keeps 10,000 lines of scrollback; there is no search. It uses your theme and the terminal font from [Appearance](../settings/#appearance).

The shell lasts as long as the tab is shown: moving to another tab or page ends it, and coming back starts a new one. A session with no typing and no output for 30 minutes is closed, and stopping the daemon ends every shell. Ending a session hangs up its terminal, as closing a terminal window does: a command still running in it stops unless it ignores the hangup (`nohup`). After a shell exits, press `Enter` to reconnect. [Cantrips](../cantrip-palette/) that need a terminal run here.

For a long-running session, use **Open in terminal** on the card, which opens your own terminal emulator.

## Golem

Build, deploy and validate with `gol`. Shown for golem repositories.

| Group | Buttons |
|-------|---------|
| Build | Build All, Images, Charts, and each project |
| Deploy | Deploy All, Images, Charts. Pick a cluster to add `--cluster` |
| Validate | All, Charts, Security |

Tick **Skip Validation** to add `--skip-validation` to build and deploy commands. Output appears below, with earlier runs kept.

## Security

Scans the repository for vulnerabilities with `gol validate security`, which uses grype.

A scan also starts by itself after a sync that changed something in the repository, from the dashboard or on the schedule, and when a scan of your directories finds a repository that has no result yet. A golem repository is built again after such a sync.

Commits that arrive in another way, by **Pull** on a card, `arc sync` or `git pull`, start no scan, and neither does the next sync, which finds them there already. Select **Rescan** after those.

While nothing changes, the last result stays, although new vulnerabilities may have been published since: select **Rescan** to look for them.

1. Select **Run Security Scan**. For a golem repository, **Rebuild SBOMs** (on by default) builds first so that the scan reads current dependencies; a repository that has no SBOMs yet is built either way. Other repositories are not built. Progress and the elapsed time are shown, and you can cancel.
2. Read the results. Severity chips filter the list, and each row has the package, installed and fixed versions, type, CVE (linked to NVD) and severity. **Rescan** runs again.
3. To have the AI CLI fix findings, select them and choose **Fix N CVEs**. It creates a worktree, analyses the CVEs, applies fixes, commits and pushes, verifies them and opens a pull request. You can cancel, resume or restart it, and **View PR** opens the result. A fix that you start again right after cancelling waits until the cancelled one has stopped. The page follows a running scan or fix again by itself after losing the connection to the daemon; if nothing is heard for 5 minutes, it says that the fix appears stalled and offers **Retry** and **Clear & Reset**.

The AI CLI and model used for fixes are set under [General](../settings/#general). A failed scan shows the error and its full output, with **Retry Scan**.

Scans run one at a time. A build is stopped after 20 minutes. The SBOMs it had written are removed, since they are not all of them, and the scan then reads the files instead and says so in its result. A build that fails by itself keeps the SBOMs it wrote, which may be only some of them, and that scan, like later ones without a rebuild, takes them as complete. A scan is stopped after 5 minutes and counts as failed, whatever it had found by then; its output up to that point is shown with the error. When the build or the scan that verifies a fix is stopped, the pull request is opened without before and after counts.

## Achievements

A compact view of the repository's golem achievements: how many are earned, the earned badges and the ones in progress, with **Show N not started** for the rest. See [Achievements](../achievements/).
