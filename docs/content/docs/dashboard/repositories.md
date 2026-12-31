+++
title = "Repositories"
description = "See the state of every tracked repository and act on it."
icon = "folder"
draft = false
toc = true
weight = 151
tags = ["dashboard", "repositories", "sync", "repo-cards"]
+++

Repositories is the home view. It shows one card for each tracked repository, with its git state and the actions you can take on it. Open it with the Arcanum logo, the Repositories icon or `Esc`.

![The Repositories view: pinned repositories first, then cards that are ahead, behind, uncommitted and frozen](../../../screenshots/repositories.jpg)

## Find and order repositories

| Control | What it does |
|---------|--------------|
| Search box | Matches the repository's name, path or branch |
| **Filter by status** | Shows All, Needs Attention, Pending PRs, Clean or Uncommitted, each with a count. A gold dot marks an active filter |
| **Sort** | Needs Attention (the default), Name A to Z or Z to A, Status Severity, Uncommitted Changes, Behind Remote, or Manual. The choice is remembered by the browser |

**Needs Attention** means a repository that has a conflict, has diverged, is missing from disk, cannot be read, [cannot be synced](#a-repository-that-cannot-be-synced) or failed to sync. Those that cannot be synced come first. A card marked **cannot be read** says nothing else about its repository; point at the mark, or open the card, for the reason.

With **Manual** sorting, a drag handle takes the place of the pin button. The order you drag the cards into is saved to the [configuration](../../configuration/).

Pinned repositories appear first, in their own section.

## Act on all repositories

| Control | What it does |
|---------|--------------|
| **Sync All** | Fetches, rebases and pushes every repository that is not frozen, eight at a time. A summary counts what was synced, cleaned, unchanged, skipped, blocked and failed. Blocked repositories and failures are then listed apart |
| Scan for repositories | Looks in every [scan root](../settings/#repositories) for new and removed repositories |
| Fleet (lightning icon) | Runs a cantrip across all repositories. Output appears in a **Fleet Operations** pane beside the cards, which opens again after a reload if the run [still goes on](../jobs/). Shown only while you have a cantrip with the scope "all repositories" |

With [auto-refresh](../settings/#general) on (every 30 minutes by default), the daemon also [syncs](#syncing) every repository that is not frozen on a schedule, so it can rebase and push task branches without being asked. A line above the cards says when the last refresh was.

## Read a card

Select a card to open the [repository page](../repository-detail/).

A card shows the name (the path is in the tooltip), the branch and the last pull. It adds chips only when they apply:

| Chip | Meaning |
|------|---------|
| Version | The repository's version. It can be turned off in [Appearance](../settings/#appearance) |
| Worktrees | How many linked worktrees there are, marked with the most urgent [state](../familiars/) among them |
| HTTPS | The remote uses HTTPS. Selecting the chip switches it to SSH |
| `↑` `↓` | Commits ahead of and behind the remote |
| `Δ` | Uncommitted changes |
| Security | The result of the last [security scan](../repository-detail/#security). Selecting it opens the Security tab |
| Sync failed | The last sync failed. The tooltip says why |

### A repository that cannot be synced

When files in the working tree stop a sync, the card gets a red frame and a **Can't sync** band. It names the first files, how many more there are, what to do, and since when, with the branch if you have changed to another one since. A Tarot card also shows a lock in place of the sigil, and the reason in place of the label.

| The card says | What to do |
|---------------|------------|
| Uncommitted changes | Commit or discard them |
| Files in the way | Untracked or ignored files are where the update writes. Move or delete them |
| Files hidden from git | The files are marked assume-unchanged. Run `git update-index --no-assume-unchanged <file>` |
| Files half-updated | An update stopped part-way. The [repository page](../repository-detail/#overview) says how to go back |
| The changes are gone | Nothing is in the way any more |

Then select **Sync**. The mark stays, also after a reload or a restart, until a sync of the repository succeeds, by hand or on the schedule.

A GitHub repository with an open pull request also shows its number, review and CI state, size, age and target branch. These are cached for up to [`pr_cache_ttl_minutes`](../../configuration/pull-requests/#pr_cache_ttl_minutes), so a pull request just opened or closed may take that long to show. To fetch them again now, use **Refresh** on [Pull Requests](../pull-requests/).

The git state of a repository is one of: Clean, Uncommitted, Ahead of Remote, Behind Remote, Diverged or Conflict.

## Card actions

| Action | When it is offered | What it does |
|--------|--------------------|--------------|
| Pin to top | Always, unless sorting is Manual | Keeps the repository in the pinned section |
| Freeze (snowflake) | Always | Leaves the repository out of **Sync All** and the scheduled sync |
| Git pull | The repository is not clean | Pulls the current branch |
| Amend last commit & force push | There is uncommitted or unpushed work, and the branch is not `main`, `master` or `release/*` | See [Amending](#amending) |
| Sync: fetch, rebase & push | Always | Syncs this repository, even when it is frozen |
| Open in terminal | Always | Opens your [terminal emulator](../settings/#general) in the repository |
| Open in editor | Always | Opens the repository in your [editor](../settings/#general) |
| Serve docs | The repository has a Hugo site in `docs/` | Runs it and links to it |
| Cantrips | Always | Opens the [cantrip palette](../cantrip-palette/) for this repository |

Pins and frozen repositories are saved in the configuration, so they apply in every browser.

### Syncing

Sync never puts uncommitted changes aside: when they are in the way, it stops, and the repository is [blocked](../../cli-reference/sync/#uncommitted-changes) until you deal with them and a sync succeeds. On the default branch it fast-forwards. On a task branch it rebases onto the remote branch and the default branch, then pushes with a lease. A branch that was deleted on the remote is cleaned up and the default branch checked out, unless it is [kept](../../cli-reference/sync/#merged-branches) because it may have unpushed commits. If a rebase conflicts, the branch is put back. See also the [known problems](../../cli-reference/sync/#known-problems) of [`arc sync`](../../cli-reference/sync/).

With the [assisted rebase](../../cli-reference/sync/#assisted-rebase) on, a conflict is handed to an agent instead. The card then shows **Agent resolving conflicts**, with **Cancel**, which stops the agent and rolls the rebase back. **Sync** on a card or repository page also retries a conflict that an agent failed at; **Sync All** does not.

A sync that changed something, scheduled or not, is followed by a [security scan](../repository-detail/#security) of that repository. One that found nothing to do is not.

One change runs on a repository at a time. Syncing a card while the scheduled sync, or another request, is at work on it reports `already syncing` and does nothing; pulling and amending it fail with the same message. A worktree that is being synced is not removed, and a clean-up skips it.

### Amending

{{< notice warning >}}
Amending rewrites history, and it includes **every** uncommitted and untracked file in the repository.
{{< /notice >}}

The dialog shows the branch and what is pending. Edit the commit message, or leave it to keep the current one. **Force push after amending** is on by default and uses `--force-with-lease`.

## Card styles and labels

The dashboard has two card styles, chosen in [Settings](../settings/#appearance):

- **Tarot** (the default) draws tall cards with a sigil made from the repository's name and a title for its state, such as "The Still" (clean), "The Unwritten" (uncommitted), "The Herald" (ahead), "The Wanderer" (behind), "The Crossroads" (diverged), "The Tower" (conflict) or "The Silent" (cannot be read). A frozen card reads "The Sleeper", one being synced "The Wheel", and one with high or critical vulnerabilities "The Ailing" or "The Afflicted". A summary card at the end of the grid counts repositories and pins and shows the next refresh.
- **Ledger** draws wide cards with the same facts and actions. Some actions appear when you hover over a card.

On Tarot cards the title under the name, unless the repository cannot be synced, is the first of these that is set and turned on:

1. A label you typed on the [repository page](../repository-detail/#card-label), up to 40 characters.
2. A label suggested by the AI CLI.
3. The title for the state.

Turn each on or off in **Settings > Appearance > Style**, which also has **Suggest missing labels**.
