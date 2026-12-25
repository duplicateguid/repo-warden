---
date: '2026-12-24'
title: 'Themes as CSS Custom Properties on the Root Element'
draft: false
icon: "palette"
description: 'Define each theme as a typed palette and apply it by setting --arc-* custom properties on the document root.'
weight: 12
tags: ["themes", "css", "frontend"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

The dashboard ships several themes and switches between them while running. Components, the third-party UI kit and plain CSS all need the current colours. How do the colours reach them?

## Considered Options

1. **CSS custom properties** set on the root element from a typed palette
2. **One stylesheet per theme**, swapped at run time
3. **Theme values passed through React** and applied as inline styles

## Decision Outcome

Chosen option: **CSS custom properties set on the root element**, because every consumer can read them, including stylesheets that know nothing about React, and changing theme does not re-render components just to recolour them.

- `src/app/lib/themes.ts` holds each theme as a typed `ArcanumTheme`.
- `CSS_VAR_MAP` is the only mapping from `--arc-*` names to theme fields.
- `applyThemeToDOM` writes the properties to the document root, sets `data-theme`, and adds the `dark` class for dark themes so Tailwind's dark variants work.
- Components refer to tokens, as in `text-[var(--arc-text-primary)]`, and not to fixed colours.

## Consequences

### Positive

- A new theme is one palette entry and needs no component changes.
- A part of the page can derive its own colours. The Tarot card face remaps the tokens for everything inside it.
- Since palettes are data, tests can check the contrast of every theme.

### Negative

- A misspelt property name fails silently in CSS, so token coverage needs its own test.
- Code that draws without CSS, such as the background canvas, needs the colours as numbers. Each theme therefore also carries animation colours.
- All themes share one set of tokens, so a colour needed by a single theme has to fit an existing token or be added to all of them.
