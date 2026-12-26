---
date: '2026-12-24'
title: 'Switchable Card Styles over One Data Contract'
draft: false
icon: "style"
description: 'Offer Ledger and Tarot repository cards as a setting, implemented as two components that take the same props.'
weight: 14
tags: ["frontend", "repo-cards", "appearance"]
params:
  status: "Superseded"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Superseded | udit | 2026-12-24 |

> Superseded by [ADR 017](../017-app-skins/): the card-style setting is replaced by the app-wide skin. The rule that both cards take the same props still holds and is carried into ADR 017.

## Context and Problem Statement

Repositories can be shown as wide cards that favour information density, or as tall illustrated cards that favour recognition and character. Both suit the same grid and offer the same actions. Should the dashboard pick one, and if not, how do two designs avoid drifting apart?

## Considered Options

1. **Two components sharing one props type**, selected by a setting
2. **One component** with style conditions throughout
3. **A single card design**

## Decision Outcome

Chosen option: **two components sharing one props type**. The layouts differ too much for conditions inside one component to stay readable, while the data and actions are identical.

- `RepoCard` (Ledger, the default) and `RepoCardTarot` (Tarot) both take `RepoCardProps`.
- `RepositoriesView` chooses the component from `appearance.cardStyle` and passes the same props either way.
- Pieces with behaviour are shared: drag and drop, repository actions, the version, worktree and count chips, and the status table.
- The Tarot sigil is computed from the repository's name, so it needs no stored data and is the same on every machine.
- Settings shows a sample card in the selected style.

## Consequences

### Positive

- Changing style is immediate and does not fetch or convert anything.
- A new field or action in a shared piece reaches both styles.
- Each layout can be redesigned without touching the other.

### Negative

- A feature placed directly in one card has to be added to the other by hand.
- Both styles need testing in every theme and in each pinned, frozen and loading state.
- Some settings, such as the card font and card labels, affect only Tarot cards.
