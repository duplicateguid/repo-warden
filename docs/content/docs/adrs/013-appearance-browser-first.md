---
date: '2026-12-24'
title: 'Appearance Settings: Browser First, Server as Fallback'
draft: false
icon: "tune"
description: 'Treat the browser copy of appearance settings as authoritative, and use the server config only when a browser has none.'
weight: 13
tags: ["appearance", "settings", "frontend"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

Fonts, sizes, density, workspace width, card style and theme are chosen in the dashboard. The right values depend on the screen: a 4K monitor and a laptop reaching the same daemon through a tunnel want different sizes. They should also apply without waiting for the server, and a new browser should not start from nothing. Where do they live?

## Considered Options

1. **Browser `localStorage` first, with server config as the fallback**
2. **Server config only**
3. **Browser only**

## Decision Outcome

Chosen option: **browser first, with server config as the fallback**. Reading `localStorage` is synchronous, so the first render already uses the right settings, and each browser keeps values that suit its screen.

`src/app/context/AppearanceContext.tsx` works as follows:

- **Start:** use the stored copy, merged over the defaults so that newly added settings have a value.
- **No stored copy:** use the defaults, then apply the `appearance` section of the server config when it arrives.
- **Change:** write to `localStorage`, and send the full settings to the server without waiting for the result.

`ThemeContext.tsx` applies the same rule to the theme.

## Consequences

### Positive

- A returning browser does not wait for the server to know its settings.
- Two screens can hold different settings against one daemon.
- A new browser starts from the most recently saved settings.
- The dashboard keeps its appearance when the server cannot be reached.

### Negative

- Editing `appearance` in `config.yaml` has no effect on a browser that already has a stored copy.
- The server holds whichever browser saved last, so it is a starting point and not a synchronised value.
- A failed save to the server is not reported.
- The first visit from a new browser can show the defaults briefly.
