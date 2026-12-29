---
date: '2026-12-29'
title: 'Contrast Floors for Every Theme'
draft: false
icon: "contrast"
description: 'Hold text to 4.5:1 and accents to 3:1 in every theme, paint labels in ink rather than in an accent, and let tests measure it.'
weight: 25
tags: ["themes", "accessibility", "frontend"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-29 |

## Context and Problem Statement

The dashboard is read at a glance, in several themes. Muted labels were once as low as 2.35:1, and about 37 components painted a label in the same accent that tinted its background. Nothing failed when a colour made text hard to read. Which contrast must every theme keep, and how is it kept?

This record collects reasons that were spread over comments in the source.

## Considered Options

1. **Two floors, with accents used for shapes and ink for words**, measured by tests
2. **One floor of 3:1 for all colours**
3. **One floor of 4.5:1 for all colours**
4. **Lighter accents**, keeping labels in the accent colour

## Decision Outcome

Chosen option: **two floors, with accents used for shapes and ink for words**.

- One floor does not fit both uses. At 3:1, labels and links are too faint. At 4.5:1 on every surface, the accents would lose the colour that makes each theme what it is.
- Lighter accents do not rescue a label on a tint of its own accent, because the tint gets lighter with it. After the accents had been lifted, such a label was still below 4.5:1 in 108 of 128 combinations at a 30% tint.

The rules:

- **Text colours** hold 4.5:1 on every surface, the hover surface included: a label that sets its own colour keeps it while its row is hovered. They also stay apart in lightness, so that the three tiers can be told from each other.
- **Accents** hold 3:1 on every surface. An accent that the app uses for text holds 4.5:1 on the surfaces that are not hovered. The test finds those accents in the source.
- **Accent buttons and badges** have an opaque fill, mixed from the accent and the surface colour, and a label in the primary text colour. A translucent fill would have a different contrast on each background, so it could not be tested.
- The fill has 10% accent, and 24% when hovered. More on hover brings the border too close to its own fill; more at rest makes the two states look the same.
- **A lifted accent keeps its hue and at least half of its colourfulness.** Otherwise a red could pass by turning orange or grey.
- The focus ring uses the brightest text colour, which cannot match the accent of the control it surrounds.

The rules are enforced by `themes.contrast.test.ts`, `controls.contrast.test.ts` and `accent-ink.guard.test.ts` in `src/app/lib/`. They read the palettes, the class strings and the component sources instead of lists kept by hand.

## Consequences

### Positive

- A palette change that makes text hard to read fails the build and names the theme and the colour.
- A new theme is checked without a new test.
- Accent controls keep the same contrast wherever they are placed.

### Negative

- A colour from a published palette may have to be adjusted before it can be used.
- Labels on accent buttons are not coloured, so the fill and the border alone carry the accent.
- Some components still break the label rule. `accent-ink.guard.test.ts` lists them with a limit for each file, which may only go down.
- A ratio does not show that a state can be recognised without colour. An icon, a border or a label has to carry that.

## Links

- Refines [ADR 012](../012-themes-as-css-custom-properties/)
