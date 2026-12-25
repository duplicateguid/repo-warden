---
date: '2026-12-24'
title: 'Hide Cantrips That Cannot Run'
draft: false
icon: "visibility_off"
description: 'Leave cantrips that cannot run on a repository out of the list, count them in the footer, and give the reason on request.'
weight: 9
tags: ["cantrips", "ux"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

Many cantrips suit only some repositories: a golem command needs a golem repository, and others depend on a condition checked in the repository itself. How should the list treat the ones that cannot run on the chosen repository?

## Considered Options

1. **Leave them out**, and explain them on request
2. **Show them disabled** in place, with a tooltip
3. **Show them all**, and let the command fail

## Decision Outcome

Chosen option: **leave them out, and explain them on request**, because the list should contain things that can be done. Disabled rows push the useful ones apart and have to be read past every time.

`partitionCantrips` in `src/app/lib/cantripPalette.ts` holds a cantrip back when:

- its `ecosystem` is not one of the repository's, or
- the daemon reported that its `condition` failed.

A held-back cantrip is still discoverable in two ways. The footer counts them and offers **Show why**. A search that matches one lists it under "Can't run on *repository*" with its reason, and it cannot be launched from there. The reason is the cantrip's own `reason` text when it has one.

If the availability check itself fails, nothing is hidden on account of a condition.

## Consequences

### Positive

- Every row in the main list can be run.
- Searching for a missing cantrip answers "why is it not here?" where the question comes up.
- Cantrip authors can write the explanation next to the condition.

### Negative

- The list differs between repositories, so positions cannot be learned by heart.
- Conditions are shell commands evaluated when the palette opens on a repository. A row can disappear a moment after opening, once the answer arrives.
- A cantrip whose check failed to run may be listed and then fail.
