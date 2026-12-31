+++
title = "Cantrip Palette"
description = "Run a command on a repository with a few keystrokes."
icon = "bolt"
draft = false
toc = true
weight = 159
tags = ["dashboard", "cantrips", "keyboard"]
+++

The cantrip palette runs [cantrips](../../plugins/cantrips/), your named commands. Press `Ctrl+K` (`Cmd+K` on macOS) from anywhere, or select the cantrip button on a card (three dots on Ledger cards, a wand on Tarot cards).

![The cantrip palette open over the dashboard, listing the cantrips of one repository by group](../../../screenshots/cantrip-palette.jpg)

## Choose where to run

The chip at the top names the target. It is the card that has focus, else the card under the pointer, else the repository page you are on, else all repositories. Press `Tab` or select the chip to choose another.

## Run a cantrip

| Key | What it does |
|-----|--------------|
| Type | Searches by label, name or group |
| `↑` `↓` | Moves through the list |
| `Enter` | Runs the cantrip, or picks the target |
| `Esc` | Goes back from the target list, or closes |

A cantrip marked **asks first** shows a confirmation before it runs.

- **All repositories** lists the cantrips that run across all of them. Their output appears in the **Fleet Operations** pane of [Repositories](../repositories/#act-on-all-repositories).
- **A repository** lists its cantrips. A terminal cantrip opens the repository's [Terminal tab](../repository-detail/#terminal). Others run in the background and report success or failure in a message. Where [background jobs](../jobs/) are available, the message says instead that the cantrip has started: it goes on when you close the page, and you [hear of it again](../jobs/#when-a-job-ends) if it fails, is interrupted or runs for 30 seconds or more. The [Jobs button](../jobs/#the-jobs-button) in the top bar lists it.

Cantrips that do not fit a repository, because of its ecosystem or a condition such as "no remote", are hidden. The footer counts them, and **Show why** lists the reasons. A search also finds them under "Can't run on".

Manage cantrips in the [Codex](../codex/#cantrips).

## Delete a repository

{{< notice warning >}}
With a repository as the target, the footer offers **Delete Repository**. It deletes the repository **from disk** and removes it from Arcanum after you choose **Delete Forever**. This cannot be undone.
{{< /notice >}}
