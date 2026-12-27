+++
title = "Codex"
description = "Manage runes, aspects and cantrips."
icon = "menu_book"
draft = false
toc = true
weight = 156
tags = ["dashboard", "codex", "plugins", "runes", "aspects", "cantrips"]
+++

The Codex is where you manage Arcanum's three kinds of plugin. Open it with its icon. See [Codex](../../plugins/codex/) for how the plugin system works.

![The Codex: runes and aspects, and the list of cantrips](../../../screenshots/codex.jpg)

The Tarot style shows runes and aspects on the left and cantrips on the right. The Ledger style has a rail with one section for each.

## Runes

[Runes](../../plugins/runes/) add commands to `arc`. Each can be turned on or off, and removed, unless it is locked. Install one from the command line:

```bash
arc rune install <source>
```

## Aspects

[Aspects](../../plugins/aspects/) add features to the dashboard. Switching one on or off adds or removes its view in the top bar straight away.

- Aspects marked as always on cannot be disabled.
- Built-in aspects can be turned off but not removed.
- `clusters` is off until you turn it on; the others that ship with Arcanum start enabled.

A link with `?aspect=<name>` opens the Codex at that aspect.

## Cantrips

[Cantrips](../../plugins/cantrips/) are named commands you run on your repositories from the [cantrip palette](../cantrip-palette/).

- Search by name, description, group or ecosystem, and filter by All, Core or User.
- Select **Add** to create one: a name with no spaces, an optional group and description, the command (for example `make lint`), and whether it applies to a single repository or all of them.
- Remove your own cantrips. Core cantrips cannot be removed.
