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

## Open in editor

The overview's **Quick Actions** include **Open in editor**, which opens the repository in your [editor](../settings/#general).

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

Tick **Skip Validation** to add `--skip-validation` to build and deploy commands. Output appears below, with earlier runs kept. With pueue installed, a command goes on when you leave or reload the page, and the tab [picks it up again](../jobs/).

## Security

Scans the repository for vulnerabilities with `gol validate security`, which uses grype.

A scan also starts by itself after a sync that changed something in the repository, from the dashboard or on the schedule, and when a scan of your directories finds a repository that has no result yet. A golem repository is built again after such a sync. The [daily scan](#daily-scan) covers the repositories that nothing else scans.

Commits that arrive in another way, by **Pull** on a card, `arc sync` or `git pull`, start no scan, and neither does the next sync, which finds them there already. Select **Rescan** after those. The daily scan reaches them too, but it does not build a golem repository that has SBOMs, so it reads the SBOMs of the last build.

While nothing changes, the last result stays until the next daily scan. To look for newly published vulnerabilities at once, or with the daily scan off, select **Rescan**.

1. Select **Run Security Scan**. For a golem repository, **Rebuild SBOMs** (on by default) builds first so that the scan reads current dependencies; a repository that has no SBOMs yet is built either way. Other repositories are not built. Progress and the elapsed time are shown, and you can cancel.
2. Read the results. Severity chips filter the list, and each row has the package, installed and fixed versions, type, CVE (linked to NVD) and severity. **Rescan** runs again.
3. To have the AI CLI fix findings, select them and choose **Fix N CVEs**. It creates a worktree, analyses the CVEs, applies fixes, commits and pushes, verifies them and opens a pull request. You can cancel, resume or restart it, and **View PR** opens the result. If the AI CLI changes nothing, the fix ends well, without a pull request, and says so. With pueue installed a fix is a [background job](../jobs/): it goes on when Arcanum restarts, and its pull request is a draft. Without, a restart ends it, and you can resume it. A fix that you start again right after cancelling waits until the cancelled one has stopped. The page follows a running scan or fix again by itself after losing the connection to the daemon; if nothing is heard for 5 minutes, it says that the fix appears stalled and offers **Retry** and **Clear & Reset**. **Clear & Reset** removes the fix and its worktree. While the cancelled run is still stopping, the page says that the last fix is being cleared and no new one can be started. If a fix was started meanwhile, nothing is removed: the page says why and shows that fix.

The AI CLI and model used for fixes are set under [General](../settings/#general). A failed scan shows the error and its full output, with **Retry Scan**.

Scans run one at a time, and [background scans](#daily-scan) wait for all others. A build is stopped after 20 minutes. When a build is stopped or fails by itself, the SBOMs it had written are removed, since they may be only some of them, and the scan then reads the files instead and says so in its result. The next scan builds again, so a repository whose build always fails is built on every scan, the daily one included. A scan is stopped after 5 minutes and counts as failed, whatever it had found by then; its output up to that point is shown with the error. When the build that verifies a fix fails or is stopped, or the scan that verifies it is stopped, the pull request is opened without before and after counts.

### Daily scan

While the daemon runs, it scans in the background each tracked repository whose last scan is more than 24 hours old, or that has never been scanned. A failed scan counts as a scan, so a repository that fails is tried again a day later. It is on by default: turn it off with **Daily security scan** under [Settings, General](../settings/#general), or with [`daily_scan`](../../configuration/repositories-and-sync/#daily_scan).

- The daemon looks for repositories that are due about a minute after it starts, and again an hour after it has finished with those it found. It takes one at a time: those never scanned first, then the longest ago. Frozen repositories are included. A repository whose directory is missing, such as one on a drive that is not mounted, is left out and keeps its last result.
- It does not rebuild SBOMs that exist. A golem repository without SBOMs is built first.
- A scan that you start, or that follows a sync or a search for repositories, goes first. It stops a background scan that is running, which saves nothing and runs again afterwards, unless yours is of the same repository.
- A background scan that a stop or restart of the daemon cuts off keeps the last result, and is picked up again about a minute after the next start.
- On Linux, the build and scan commands of a background scan run at `nice 19` and in the idle I/O class. That does not reach work that another process does for them, such as an image build in the Docker daemon.
- A background scan [notifies](../../configuration/notifications/#background-scans) only when it finds more vulnerabilities than the last completed scan did.

## Achievements

A compact view of the repository's golem achievements: how many are earned, the earned badges and the ones in progress, with **Show N not started** for the rest. See [Achievements](../achievements/).
