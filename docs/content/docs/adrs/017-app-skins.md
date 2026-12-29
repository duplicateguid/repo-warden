---
date: '2026-12-25'
title: 'App Skins as a Registry of Slots'
draft: false
icon: "palette"
description: 'Make the overall look of the dashboard a skin: a stylesheet plus optional presenters in named slots, over view logic that every skin shares.'
weight: 17
tags: ["frontend", "appearance", "skins"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-25 |

## Context and Problem Statement

The Tarot style of [ADR 014](../014-switchable-card-styles-shared-contract/) changed only the repository cards. A look that covers every tab touches the dock, the panels, the tables and several page layouts, and further looks may follow. How can a look be added without editing each view again, and without the looks drifting apart in what they do?

## Considered Options

1. **A registry of skins**, each a stylesheet plus optional components for named slots, over shared view logic
2. **A check of the active style in each view**
3. **A separate set of views per look**

## Decision Outcome

Chosen option: **a registry of skins over shared view logic**, because a new look then touches the registry and its own files, not the views.

This supersedes the card-style setting of ADR 014: the `card_style` setting is replaced by `skin`, and the repository card follows from the skin. It keeps ADR 014's rule that alternative components take one shared props type, and applies it to every slot.

- A **skin** is the overall look. A **theme** is the colour palette ([ADR 012](../012-themes-as-css-custom-properties/)). Any skin works with any theme.
- `src/app/skins/registry.ts` holds `SKINS`, one `SkinDefinition` each. There are two: `ledger` (flat panels, wide cards) and `tarot` (tall framed paper cards; tables and settings drawn open on the theme's ground). `tarot` is the default, and each skin names the theme it ships with.
- A skin changes the look in two layers:
  - **Stylesheet.** Views use primitives (`Surface`, `SurfaceHeader`, `DataTable`, `EntityCard`, `Slip`) that render semantic classes, and `src/styles/skins/<id>.css` (with further `<id>-*.css` sheets when it is long) styles them under `[data-skin='<id>']`.
  - **Presenters.** Where the layout differs, the view renders `<SkinSlot name="...">`. A presenter takes data and callbacks and fetches nothing. The repository cards are the exception: their pull request badge loads its own data. The slots and their props are listed in `src/app/skins/slots.ts`.
- Ledger fills every slot, so it is both the contract and the fallback: a slot a skin leaves out is drawn by Ledger's presenter.
- A view does not ask which skin is active. A difference belongs in a primitive, a slot or a field of the definition, and a test scans the sources for comparisons of the skin id.
- The dashboard stores `appearance.skin`. A stored `card_style` is still read when no skin is stored, and is not written by the dashboard.
- The server does not list the skins. It accepts any lower-case slug of up to 32 characters, and the registry decides which ids are known, so adding a skin changes no Go code.

## Consequences

### Positive

- Changing skin is immediate and does not fetch or convert anything.
- A skin that changes little is small: a registry entry and a stylesheet.
- Data loading, selection and actions are written once and behave the same under every skin.

### Negative

- A feature placed inside one presenter has to be added to the others by hand.
- Every skin needs testing in every theme.
- The server checks only the shape of a skin id, so a mistyped but well-formed id is stored, and the dashboard draws the default skin for it, or the one matching `card_style` when that is set.
- The paper rules used by Tarot are scoped to `[data-skin='tarot']`, so a second skin on paper has to supply its own rather than reuse them.
- A setting can apply to one skin only: `pr_layout` to Ledger, the card font and card labels to Tarot cards.
