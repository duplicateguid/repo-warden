---
date: '2026-12-24'
title: 'One Global Cantrip Palette with a Target Chip'
draft: false
icon: "keyboard_command_key"
description: 'Open cantrips from anywhere with Ctrl+K in a single palette whose chip shows, and changes, where they will run.'
weight: 10
tags: ["cantrips", "ux", "keyboard"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

A cantrip runs on one repository, or on all of them. The user may be looking at the grid, a repository's page, or an unrelated view. How do they start one from any of these and stay certain about where it will run?

## Considered Options

1. **One global palette** with an explicit, changeable target
2. **A menu on each repository card**, plus a separate menu for fleet cantrips
3. **A palette that always asks for the repository first**

## Decision Outcome

Chosen option: **one global palette with an explicit target**, because it works from every view and never leaves the target implied.

`CantripPaletteProvider` owns the only palette. Ctrl+K, or Cmd+K, picks the starting target in this order:

1. the card that holds keyboard focus
2. the card under the pointer
3. the repository whose page is open
4. all repositories, which lists the fleet cantrips

The target is shown as a chip beside the search box. Tab or a click on it swaps the list for a repository picker. The button on a card opens the same palette, already pointed at that card.

The shortcut is handled in the capture phase, so a focused control cannot take the key first.

## Consequences

### Positive

- One component covers per-repository and fleet cantrips, by keyboard and by mouse.
- The common case, acting on the card being looked at, needs no picking.
- The chip names the target before anything runs.

### Negative

- The starting target depends on where the pointer rests, which can surprise. The chip, and a confirmation on cantrips marked `confirm`, are the safeguards.
- Ctrl+K never reaches the Terminal tab's shell, where it normally deletes to the end of the line.
- Tab changes the target, so it does not move focus out of the search box as it usually would.
