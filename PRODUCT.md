# Product

## Register

product

## Users

Solo developers and small teams who keep dozens-to-hundreds of git repositories cloned
locally and need to see, at a glance, what state everything is in. They live in a terminal
and an editor; Arcanum is the third window — usually on a second monitor, often open all
day, frequently glanced at rather than read.

Their context is interruption-heavy: "did that PR land?", "which repos are behind?",
"is that cluster still green?", "is that vulnerability fixed?". The job to be done is
**situational awareness across many repositories, with the ability to act without leaving
the surface** — pull, refresh, open a session, review a pull request, triage a vulnerability.

The primary task on any given screen is scanning, not composing. Density and legibility
beat decoration; a screen that takes two seconds to parse has failed.

## Product Purpose

Arcanum is a single Go binary (`arc`) with an embedded React dashboard, served over trusted
HTTPS at `https://arcanum/` as a local systemd service on Linux. It discovers, monitors, and manages
every cloned git repository on the machine — plus the PRs, clusters, and security findings
attached to them — with no database and no cloud dependency.

It exists because the alternative is a dozen terminal tabs and a browser full of forge tabs.
Success is when a developer can answer "what is the state of my world?" in one glance, and
act on the answer in one click.

## Brand Personality

**Arcane, instrument-like, quiet.**

Arcanum's vocabulary is deliberately occult-library — Runes, Cantrips, Codex, Aspects,
tome-page sheets, arcane binding edges. That flavor is real and should
stay: it makes a repo manager feel like an observatory instrument rather than a CRUD table.

But the flavor is always **subordinate to legibility**. The arcane register lives in naming,
in the dark themed shell, in small ornaments and glows at the edges of surfaces — never in
anything that costs a user a millisecond of reading time. If a flourish makes a status
harder to read, the flourish loses.

Voice: precise, unfussy, lightly literary. Labels are nouns and verbs, not marketing.
Emotional goal: calm control. The user should feel like they're at a console that knows
more than they do and is telling them only what matters.

## Anti-references

- **Generic shadcn/Tailwind dashboard defaults.** Slate-gray cards on slate-gray background,
  identical rounded rectangles in a 3-column grid, zero identity. The starter theme this
  project shipped with is an anti-reference, not a target.
- **The hero-metric template.** Giant numbers with tiny labels and gradient accents. This is
  an instrument panel, not a SaaS pitch deck.
- **Fantasy-game UI.** Ornate frames, parchment textures, blackletter, glowing rune borders on
  everything. The arcane note is a whisper, not a costume.
- **Consumer-cloud spaciousness.** Airy 32px paddings and 3-items-per-screen density. Users
  are scanning hundreds of repos.
- **Glassmorphism as decoration.** Arcanum genuinely uses glass for shell chrome floating over
  a live background; that is purposeful. Blur applied to inner content "because it looks
  premium" is not.

## Design Principles

1. **Scannability is the product.** Every screen is read at a glance before it is read
   properly. Status must be resolvable by shape and color position, not by parsing text.
2. **Density with air in the right places.** Tight rows, generous separation between
   *groups*. The density toggle is a first-class feature, so every surface must survive
   both comfortable and compact rhythms.
3. **The flavor lives at the edges.** Arcane character belongs in naming, chrome, ornaments,
   and motion at the periphery — never between the user and a value they need to read.
4. **Act without leaving.** Any state the dashboard reports should be actionable in place.
   Read-only surfaces are a failure of imagination.
5. **Themeable by construction.** Nothing hard-codes a color. Seven themes, one of them
   light, all have to hold up, so every new surface composes from the `--arc-*` and
   shadcn token layers.

## Accessibility & Inclusion

Best-effort rather than a formally certified WCAG level, with a hard floor:

- **Contrast:** body text ≥4.5:1 against its actual surface (including glass surfaces, where
  the effective background is a blend), large/bold text ≥3:1. Muted text on glass is the
  known risk area and gets checked, not assumed.
- **Keyboard:** every action reachable without a mouse; visible focus rings that survive the
  themed `--ring` token in all themes.
- **Motion:** the background animation and all reveals honor `prefers-reduced-motion: reduce`.
  This runs on a second monitor all day; ambient motion must never be mandatory.
- **Color independence:** status is never encoded in hue alone — pair with icon, glyph, or
  label so red/green deficiency doesn't cost information.
