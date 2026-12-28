---
date: '2026-12-24'
title: 'Bundle the Default Card Font'
draft: false
icon: "font_download"
description: 'Ship IM Fell English inside the dashboard for Tarot cards, and load no font from a CDN.'
weight: 16
tags: ["fonts", "frontend", "repo-cards"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-24 |

## Context and Problem Statement

Tarot cards depend on their typeface for their look, and few machines have a suitable one installed. The interface and code fonts are named font stacks that fall back to whatever the system has, which is acceptable for them but not here. Where should the default card font come from?

## Considered Options

1. **Bundle it** with the dashboard
2. **Load it from a font CDN**
3. **Use a system serif stack** and accept the variation

## Decision Outcome

Chosen option: **bundle it**, because the card then looks the same on every machine, offline included, and opening a local tool does not contact a third party.

- `src/styles/fonts.css`, imported by `src/main.tsx`, declares the upright and italic Latin faces of IM Fell English from the WOFF2 files in the `@fontsource/im-fell-english` package. Vite emits them as assets, and they are embedded in the binary with everything else.
- `src/app/lib/fonts.ts` makes it the default card font, ahead of a serif fallback stack.
- The server's content security policy has `font-src 'self'`, so the browser would refuse a font from another host.
- The font is under the SIL Open Font License 1.1 and is credited in `ATTRIBUTIONS.md`.

Only this font is bundled. Every other choice in Settings names an installed family with fallbacks.

## Consequences

### Positive

- The default card needs no installed font and no network.
- No font host learns when the dashboard is opened.

### Negative

- The font files add about 120 kB to the binary. Only WOFF2 is bundled, which every supported browser reads.
- Only the Latin subset is included; other scripts fall back to the serif stack.
- Updating the font means updating a package and releasing.
- Other fonts offered in Settings may look different, or have no effect, where they are not installed.
