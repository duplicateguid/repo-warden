+++
title = "Appearance"
description = "Theme, skin, fonts, layout and Tarot card labels."
icon = "palette"
draft = false
toc = true
weight = 440
tags = ["configuration", "appearance", "themes", "skins", "fonts", "repo-cards"]
+++

Change these in **Settings → Appearance**. Each browser also remembers its own choice, and that wins over the file: editing the file affects only a browser that has not saved a choice of its own.

## `theme`

The colour theme. Default: `arcanum`.

| Value | Name |
|-------|------|
| `arcanum` | Arcanum |
| `tokyo-night` | Tokyo Night |
| `neon-arcana` | Neon Arcana |
| `ember-obsidian` | Ember & Obsidian |
| `synthwave` | Synthwave |
| `rose-pine` | Rosé Pine |
| `obligatory-light` | Obligatory Light Theme |

The dashboard ignores a value it does not know. Any theme works with any skin, and choosing a skin does not change the theme.

## `appearance`

| Key | Default | Allowed values |
|-----|---------|----------------|
| `skin` | `tarot` | `tarot`, `ledger` |
| `ui_font` | `inter` | `inter`, `system`, `ibm-plex-sans`, `roboto`, `helvetica`, `georgia` |
| `ui_font_size` | `16` | 12–20 |
| `code_font` | `jetbrains-mono` | `jetbrains-mono`, `fira-code`, `cascadia-code`, `hack`, `source-code-pro`, `ibm-plex-mono`, `system-mono` |
| `code_font_size` | `13` | 10–18 |
| `terminal_font` | `jetbrains-mono` | as `code_font` |
| `terminal_font_size` | `13` | 10–20 |
| `card_font` | `im-fell` | `im-fell`, `serif`, `palatino`, `bookman`, `interface`, or a `ui_font` value |
| `card_font_size` | `18` | 14–26 |
| `sidebar_icon_size` | `small` | `small`, `medium`, `large` |
| `workspace_width` | `comfortable` | `compact`, `comfortable`, `wide`, `extra-wide` |
| `density` | `comfortable` | `comfortable`, `compact` |
| `show_version` | `true` | boolean |
| `label_custom` | `true` | boolean |
| `label_ai` | `true` | boolean |
| `label_state` | `true` | boolean |
| `background_glyphs` | `auto` | `auto`, `classic`, `arcane` |

- **Skin** is the overall look: Tarot draws tall paper cards, Ledger draws wide cards on flat panels. It is set under **Style**. To build one of your own, see [Adding a skin](../../contributing/adding-a-skin/).
- **Fonts**: `ui_*` is the interface, `code_*` is log and command output, `terminal_*` is the built-in terminal, and `card_*` is the titles on Tarot cards. Sizes are in pixels. Inter and IM Fell English (`im-fell`) ship with Arcanum; the other fonts must be installed on your machine, with a fallback if they are not. **Reset** under **Fonts** restores fonts and sizes only.
- **Layout**: `sidebar_icon_size` scales the navigation icons, `workspace_width` sets how wide the centred content panel can grow, and `density` tightens lists and grids.
- **`show_version`** shows each repository's version on its card.
- **`background_glyphs`**: `classic` draws plain outlines and orbs, `arcane` draws sigils, and `auto` follows the skin (`arcane` with Tarot, `classic` with Ledger).

```yaml
appearance:
  skin: ledger
  ui_font_size: 15
  code_font: fira-code
```

## Tarot card labels

The line under the name on a Tarot card comes from the first source that is switched on and has text:

1. A label you typed (`label_custom`).
2. A suggestion from your [AI CLI](../ai-cli/) (`label_ai`).
3. A title that follows the git state (`label_state`).

Switch all three off for no label.

### `repo_labels`

The dashboard stores labels here, keyed by repository path:

```yaml
repo_labels:
  /home/user/Git/project-alpha:
    custom: the watcher       # typed by you
    suggested: The Builder    # last suggestion from the AI CLI
```

A suggestion is requested only when you press **Suggest**, **Suggest again** or **Suggest missing labels**. The AI CLI gets the repository's name, its top-level file names and the start of its README, runs with no tools, and the reply is kept only if it is one to five plain words.

## Upgrading

Versions before skins saved `card_style: ledger` and `theme: tokyo-night` to the file, so an install that ran one of them stays on Ledger and Tokyo Night until you change them, even if you never chose them.

`card_style` is the older form of `skin` and is still read when a file has no `skin`: `tarot` selects Tarot and any other value selects Ledger. When both are present, `skin` wins.
