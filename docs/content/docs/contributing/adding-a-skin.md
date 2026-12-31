+++
title = "Adding a skin"
description = "Register, style and test a new dashboard skin."
icon = "palette"
draft = false
toc = true
weight = 540
tags = ["contributing", "skins", "appearance", "frontend"]
+++

A skin is the overall look of the dashboard; the colour theme is separate and any skin must work with every theme. [ADR 017](../../adrs/017-app-skins/) records why it is built this way. Paths below are relative to `projects/arcanum`.

## 1. Register it

In `src/app/skins/registry.ts`, add the id to the `SkinId` type and add a `SkinDefinition` to `SKINS`. Every field is required:

| Field | What it sets |
|-------|--------------|
| `id` | The stored value. It must match the key in `SKINS`. |
| `label` | The name shown in **Settings → Appearance → Style**. |
| `description` | One sentence shown under the label. |
| `cardStyle` | Which repository card the skin pairs with: `ledger` or `tarot`. It also picks the sample drawn in Settings, and `tarot` shows the card label settings. |
| `repoGrid` | A function from the workspace width to the classes of the repository grid (see `repoGrid.ts`). |
| `paperGround` | Whether the stylesheet puts panels on paper. It turns on the paper checks in the contrast suite, and the card primitives draw paper faces. |
| `ownPullRequestList` | Whether the skin has its own `pullRequestList` presenter. Settings then hides **List Layout** (`pr_layout`) and **Expanded view** (`pr_expanded_view`). |
| `glyphSet` | Background glyphs drawn while that setting is `auto`: `classic` or `arcane`. |
| `defaultTheme` | The theme the skin ships with. It is used only while this skin is the default and no theme is stored. |
| `slots` | The presenters the skin replaces. `{}` keeps Ledger's layouts. |

The server needs no change: it stores any id that is a lower-case letter followed by up to 31 lower-case letters, digits or hyphens, so keep the new id to that shape. It treats any other id as unset. Update the `skin` values in the [configuration](../../configuration/) and [API](../../api-reference/) references.

## 2. Write the stylesheet

Create `src/styles/skins/<id>.css` and import it in `src/styles/index.css`. Scope rules to `[data-skin='<id>']`, which the app sets on the root element, and put them in `@layer components` so that a view's utility classes can still adjust one instance.

Style the classes the primitives render. The stylesheet test requires at least `.arc-surface`, `.arc-surface-header`, `.arc-table-head-cell` and `.arc-table-cell`, and a red rim for `[data-tone='danger']` cards and slips. `ledger.css` is the shortest complete example. The Stats day chart also carries `.arc-chart-window` and `.arc-chart-bar`, which are optional: `tarot-chart.css` uses them to draw the bars in a dark window.

A stylesheet that would pass 500 lines is split into `<id>.css` and further `<id>-<part>.css` sheets in the same directory, as Tarot's is: `tarot.css` (the paper ground), `tarot-tables.css`, `tarot-cards.css` and `tarot-chart.css`. Import them in `index.css` in the order the cascade needs. The skin tests find a skin's sheets by that name and read all of them, in import order.

A paper skin (`paperGround: true`) has more to do. The contrast suite reads the paper, light-theme, frozen-card and sick-card rules from the skin's own stylesheets. The `.arc-paper` rules in `tarot.css` apply only under `[data-skin='tarot']`, so a second paper skin writes its own under its own id. In a dark theme Tarot draws panels, slips and rail strips on night paper (the same grain on a dark ground, in the theme's light text) through one `html.dark :is(…)` rule; the contrast suite applies that rule to the panel cases when the skin has it. The app shell wraps every tab's content in `OpenSurfaces`: on a paper skin each `Surface` inside is then drawn open as `.arc-block`, with no ground or frame and a rule between neighbours, while Ledger still draws it as a panel. A `Surface` outside the shell (a dialog) is still a framed night-paper panel. A list of slips with the class `arc-open-list` (the cantrips) is drawn the same way: one per row, a rule under each, no box.

## 3. Add presenters, only where the layout differs

Put them in `src/app/skins/<id>/` and list them in the skin's `slots` as lazy imports. A presenter takes the slot's props from `src/app/skins/slots.ts`, receives data and callbacks, and fetches nothing. The repository cards are the exception: their pull request badge loads its own data. View state of its own, such as a grouping choice, stays in the presenter.

| Slot | Replaces |
|------|----------|
| `repoCard` | One repository on the Repositories grid |
| `deckSummary` | The summary after the last card (empty in Ledger) |
| `pullRequestList` | The Pull Requests page below the header |
| `familiarList` | The table of the Familiars page, below its filter bar |
| `familiarStateFilter` | The state filter at the start of the Familiars filter bar |
| `instructionKindFilter` | The finding filter of the Familiars page's Instructions/rules tab |
| `clusterOverview` | The Overview pane of Clusters |
| `codexCatalog` | The listing of one Codex section |
| `golemStats` | The golem summary of one repository |
| `achievementList` | The trophy case of achievements, on the Achievements destination and a repository's Achievements tab |
| `dock` | The navigation in the panel header |
| `secondaryRail` | The sub-section rail |

A `repoCard` presenter must not render again because another card changed. Wrap it in `memo`, and take `ordinal` out of the props before it: the ordinal changes for every card that another one passes. `src/app/views/repoGrid.renderCount.test.tsx` counts the renders of each skin's cards.

Do not test which skin is active in a view. If a view needs to differ, add a primitive, a slot or a definition field.

## Adding a slot

1. Add a line with its props type to `SlotProps` in `src/app/skins/slots.ts`.
2. Register the Ledger presenter in `registry.ts`. The compiler requires it, because Ledger is the fallback.
3. Render `<SkinSlot name="..." />` from the view in place of the old markup. The names `name` and `fallback` are reserved and cannot be slot props.
4. Add fixture props to `FIXTURES` and the expected text to `EXPECTED` in `registry.test.tsx`. If a skin leaves the slot visibly empty on purpose, list it in `EMPTY_SLOTS`.

## Guard tests

`task build-arcanum` runs these with the rest of the suite. All are in `src/app/skins/`.

| Test | Checks |
|------|--------|
| `registry.test.tsx` | Each skin has a real default theme and every slot renders from its fixture |
| `SkinSlot.test.tsx` | A skin with no slots falls back to Ledger |
| `skins.contrast.test.ts` | Inks, accents, edges and controls on paper meet the contrast floors in every theme |
| `stylesheets.test.ts` | Every stylesheet in `skins/` is imported and belongs to a skin; each skin styles the primitives, and declares paper exactly when `paperGround` says so |
| `skinIdComparison.guard.test.ts` | No source outside `skins/` compares the skin id |
