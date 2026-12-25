---
date: '2026-12-24'
title: 'A Fixed Source Chain for Card Labels'
draft: false
icon: "label"
description: 'Resolve the label on a Tarot card from the user text, then an AI suggestion, then a title that follows git state.'
weight: 15
tags: ["repo-cards", "ai", "frontend"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

A Tarot card has a short line under the repository's name. It could be something the user wrote, something an AI CLI suggested, or a title that reflects git state, such as "The Still" for a clean repository. When more than one exists, which is shown?

## Considered Options

1. **A fixed chain**: custom, then AI suggestion, then state title, each with a switch
2. **One stored label** that every source overwrites
3. **A source selected per repository**

## Decision Outcome

Chosen option: **a fixed chain with a switch per source**, because what a person typed should always win, and a card should have a sensible label with no setup at all.

- `resolveCardLabel` in `src/app/lib/repoLabel.ts` returns the first source that is switched on and has text. With all three off, the card has no label.
- The custom and suggested texts are stored separately, per repository, under `repo_labels` in `config.yaml`. A new suggestion never replaces what the user wrote.
- State titles are computed when drawing and are never stored.
- Suggestions are made only on request, by the AI CLI chosen in Settings.

Repository content goes into the suggestion prompt, so `internal/repolabel` limits what the model can do with it: the CLI runs in the system's temporary directory, in a mode meant for plain text, with no tools approved. A reply longer than five words is rejected.

## Consequences

### Positive

- Clearing a custom label brings back the suggestion or the state title.
- The feature works without an AI CLI.
- The order is one rule, easy to state in Settings and to test.

### Negative

- The order cannot be changed, only sources switched off.
- A custom or suggested label takes the place of the state title. Git state then shows through the ink colour and the tooltip.
- Asking for a suggestion sends the repository's name, top-level file names and the start of its README to the AI provider.
