+++
title = "Plugin System"
description = "Extend Arcanum with Runes, Cantrips, and Aspects."
icon = "extension"
draft = false
toc = true
weight = 270
tags = ["plugins", "runes", "cantrips", "aspects"]
+++

Plugins add commands, shortcuts and dashboard views to Arcanum. There are three kinds, and the Codex lists what is available.

| Kind | What it adds | Start with |
|------|--------------|------------|
| **Cantrip** | A shell command you run on one repository or all of them | [Cantrips](cantrips/) |
| **Rune** | A new `arc` command, backed by an executable | [Runes](runes/) |
| **Aspect** | A dashboard view you can turn on and off | [Aspects](aspects/) |

Two aspects have their own pages, [Familiars](familiars/) and [Clusters](cluster-aspect/). See also the [Codex](codex/), the [Golem example](example-golem/) and the [plugin API](api/).

An installed rune or aspect lives in a directory whose name must equal the `name` in its manifest. A directory without a manifest is ignored.
