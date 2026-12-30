+++
title = "Stats"
description = "How you use Arcanum, recorded on your machine."
icon = "bar_chart"
draft = false
toc = true
weight = 157
tags = ["dashboard", "stats"]
+++

Stats shows what you have done in Arcanum: which features and cantrips you use, and what has failed. Open it with its icon. The data is recorded on this machine only, in `~/.config/arcanum/stats.json`. If that file cannot be parsed, Arcanum renames it to `stats.json.corrupt-<time>`, starts an empty record and names the new file in the [daemon log](../../configuration/server-and-tls/#logs).

![The Stats view: actions per day, feature and cantrip usage, and grouped errors](../../../screenshots/stats.jpg)

| Control | What it does |
|---------|--------------|
| 7d, 14d, 30d, 90d | The period to show. 14 days is the default, and 90 days are kept |
| **Export JSON** | Downloads the data as `arcanum-stats.json` |
| **Reset** | Deletes the recorded data. You are asked to confirm, and it cannot be undone |

The view has four parts:

- **Actions per day**: a chart of your activity.
- **Feature usage**: each feature, how often you used it, its share and when you last used it.
- **Cantrips**: each cantrip's runs, failures, median duration and last run.
- **Errors, grouped**: when an error was last seen, where it came from, its message and how many times it happened.
