+++
title = "Achievements"
description = "Badges earned by the golem runs and security scans of a repository."
icon = "emoji_events"
draft = false
toc = true
weight = 158
tags = ["dashboard", "achievements", "golem", "security"]
+++

Achievements lists the golem achievements of one repository: each badge, what it takes, the tier reached and how far away the next one is.

Its icon appears when the `achievements` aspect is on (it is by default; see the [Codex](../codex/)) and at least one tracked repository is built with golem.

![The Achievements view: the completion ring, earned and in-progress badges and the detail of one](../../../screenshots/achievements.jpg)

## Choose what you see

| Control | What it does |
|---------|--------------|
| Repository pills | Pick the repository |
| 7d, 30d, All | Pick the period. 30 days is the default |
| Show | All, Earned, In progress or Locked |

The address keeps the repository, period and selected badge, so you can link to a view: `?repo=<id>&days=<n>`.

## Read the case

The first card shows how many achievements are earned, split by tier (Bronze, Silver, Gold), the latest one and those almost there. Below, badges are grouped into **Runs** and **Security**. Select a badge for its details.

The figures come from golem's stats plugin (`gol stats`). If the plugin does not answer, Arcanum works out its own achievements from the saved runs and says so. A repository with no saved runs or security scans on this machine shows that instead.

Each repository also has a compact [Achievements tab](../repository-detail/#achievements).
