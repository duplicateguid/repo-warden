/**
 * Font catalog and appearance application helpers.
 *
 * The dashboard exposes three independently-configurable typographic
 * surfaces, each with a curated family list and a pixel size:
 *   - `ui`       — the general sans interface text
 *   - `code`     — monospace code & log output panes
 *   - `terminal` — the integrated xterm.js terminal
 *   - `card`     — the name, label and numerals on Tarot repository cards
 *
 * Font families are referenced by stable `id`s (persisted in config); each id
 * resolves to a CSS font-family *stack* so an unavailable family degrades
 * gracefully to the next entry. No font binaries are bundled — the curated
 * lists name common/system families with sensible fallbacks.
 */

import { DEFAULT_SKIN_ID, isSkinId, resolveSkin, type SkinId } from '../skins/registry';
import type { GlyphSet } from '../components/BackgroundAnimation';

export type FontGroup = 'ui' | 'code' | 'terminal' | 'card';

export interface FontOption {
  id: string;
  label: string;
  /** Full CSS font-family stack, ending in a generic family. */
  stack: string;
}

/** The id of the interface font that ships with arcanum, so it needs nothing installed. */
export const UI_FONT_BUNDLED = 'inter';

/** Sans families offered for the general UI. */
export const UI_FONTS: FontOption[] = [
  { id: 'system', label: 'System Default', stack: 'system-ui, -apple-system, "Segoe UI", sans-serif' },
  { id: UI_FONT_BUNDLED, label: 'Inter', stack: '"Inter Variable", "Inter", system-ui, sans-serif' },
  { id: 'ibm-plex-sans', label: 'IBM Plex Sans', stack: '"IBM Plex Sans", system-ui, sans-serif' },
  { id: 'roboto', label: 'Roboto', stack: '"Roboto", system-ui, sans-serif' },
  { id: 'helvetica', label: 'Helvetica / Arial', stack: '"Helvetica Neue", Helvetica, Arial, sans-serif' },
  { id: 'georgia', label: 'Georgia (Serif)', stack: 'Georgia, "Times New Roman", serif' },
];

/** Monospace families offered for the code/output and terminal surfaces. */
export const MONO_FONTS: FontOption[] = [
  { id: 'jetbrains-mono', label: 'JetBrains Mono', stack: "'JetBrainsMono Nerd Font', 'JetBrains Mono', 'FiraCode Nerd Font', monospace" },
  { id: 'fira-code', label: 'Fira Code', stack: "'FiraCode Nerd Font', 'Fira Code', monospace" },
  { id: 'cascadia-code', label: 'Cascadia Code', stack: "'Cascadia Code', 'Cascadia Mono', monospace" },
  { id: 'hack', label: 'Hack', stack: "'Hack Nerd Font', 'Hack', monospace" },
  { id: 'source-code-pro', label: 'Source Code Pro', stack: "'Source Code Pro', monospace" },
  { id: 'ibm-plex-mono', label: 'IBM Plex Mono', stack: "'IBM Plex Mono', monospace" },
  { id: 'system-mono', label: 'System Monospace', stack: 'ui-monospace, SFMono-Regular, Menlo, monospace' },
];

/** The id of the card font that follows whatever the Interface font is. */
export const CARD_FONT_INTERFACE = 'interface';

/** The id of the card font that ships with arcanum, so it needs nothing installed. */
export const CARD_FONT_BUNDLED = 'im-fell';

/**
 * Families offered for Tarot card titles: the bundled display face, system
 * serifs, "Same as Interface", then the interface families themselves.
 */
export const CARD_FONTS: FontOption[] = [
  { id: CARD_FONT_BUNDLED, label: 'IM Fell English', stack: '"IM Fell English", ui-serif, Georgia, Cambria, "Times New Roman", serif' },
  { id: 'serif', label: 'System Serif', stack: 'ui-serif, Georgia, Cambria, "Times New Roman", serif' },
  { id: 'palatino', label: 'Palatino', stack: '"Palatino Linotype", Palatino, "URW Palladio L", "Book Antiqua", serif' },
  { id: 'bookman', label: 'Bookman', stack: '"URW Bookman", "Bookman Old Style", Bookman, serif' },
  { id: CARD_FONT_INTERFACE, label: 'Same as Interface', stack: 'var(--arc-ui-font)' },
  ...UI_FONTS,
];

/** Font options available per surface. */
export const FONT_GROUPS: Record<FontGroup, FontOption[]> = {
  ui: UI_FONTS,
  code: MONO_FONTS,
  terminal: MONO_FONTS,
  card: CARD_FONTS,
};

/** Allowed pixel-size range and default per surface. */
export const SIZE_LIMITS: Record<FontGroup, { min: number; max: number; default: number }> = {
  ui: { min: 12, max: 20, default: 16 },
  code: { min: 10, max: 18, default: 13 },
  terminal: { min: 10, max: 20, default: 13 },
  // The card size is the repo name; the label under it scales with it.
  card: { min: 14, max: 26, default: 18 },
};

export interface AppearanceSettings {
  uiFont: string;
  uiFontSize: number;
  codeFont: string;
  codeFontSize: number;
  terminalFont: string;
  terminalFontSize: number;
  /** Typeface and name size of Tarot card titles. */
  cardFont: string;
  cardFontSize: number;
  sidebarIconSize: SidebarIconSize;
  workspaceWidth: WorkspaceWidth;
  density: Density;
  /** Whether the resolved repo version is shown on repo cards. */
  showVersion: boolean;
  /** The overall look of the dashboard, including which repository card it draws. */
  skin: SkinId;
  /**
   * Which sources may supply a Tarot card's label. The first that has a text
   * wins, in this order: typed by the user, suggested by the AI CLI, state title.
   */
  labelCustom: boolean;
  labelAi: boolean;
  labelState: boolean;
  /** Which glyph set the animated background draws. */
  backgroundGlyphs: BackgroundGlyphs;
}

/**
 * Repository card style. `ledger` is the original wide card; `tarot` is a tall
 * framed card carrying a sigil generated from the repo name.
 */
export type CardStyle = 'ledger' | 'tarot';

/**
 * Which glyph set the animated background draws. `auto` follows the skin:
 * arcane sigils under Tarot, classic shapes under Ledger.
 */
export type BackgroundGlyphs = 'auto' | 'classic' | 'arcane';

/** The valid background glyph settings, used for validation and option lists. */
export const BACKGROUND_GLYPHS: readonly BackgroundGlyphs[] = ['auto', 'classic', 'arcane'];

/** Sidebar (floating dock) icon scale. `small` preserves the original sizing. */
export type SidebarIconSize = 'small' | 'medium' | 'large';

/** Content panel width preset. `comfortable` is the default. */
export type WorkspaceWidth = 'compact' | 'comfortable' | 'wide' | 'extra-wide';

/**
 * Global spacing density for lists, grids, and cards. `comfortable` preserves
 * the original roomy spacing; `compact` tightens it (matching the 4K mockups).
 * Applied to the document root as a `data-density` attribute; components opt in
 * by consuming the `--arc-density-*` CSS custom properties (see `theme.css`).
 */
export type Density = 'comfortable' | 'compact';

/** The valid density values, used for validation and option lists. */
export const DENSITIES: readonly Density[] = ['comfortable', 'compact'];

/**
 * Pixel sizing for the floating dock per icon-size preset: `item` is the square
 * nav button, `icon` the glyph inside it. `small` matches the historical
 * `w-11`/`w-5` values so the default layout is unchanged.
 */
export const SIDEBAR_ICON_SIZES: Record<SidebarIconSize, { item: number; icon: number }> = {
  small: { item: 44, icon: 20 },
  medium: { item: 52, icon: 24 },
  large: { item: 60, icon: 28 },
};

/**
 * Content-panel `max-width` per workspace-width preset. Each is viewport-relative
 * (so windowed laptops scale fluidly) wrapped in a `clamp()` with a shared floor
 * (small windows stay usable) and a per-preset ceiling that **caps the panel as a
 * centered float** — it never grows to fill very wide/4K displays. Instead it
 * stays narrow and centered, leaving large balanced gutters that intentionally
 * reveal the arcane background animation.
 *
 * The default `comfortable` preset caps at **1500px**, wide enough for a
 * three-zone workspace. A clamp's ceiling only engages once the viewport reaches
 * `ceiling / vw-fraction`, so `comfortable` (1500px / 0.85) holds its fluid
 * `85vw` up to ~1765px: a 1366px laptop still fills comfortably (~1161px)
 * rather than feeling cramped, a 1920px display lands on the 1500px float, and
 * 1440p/4K/ultrawide settle there too with growing gutters. The other presets
 * engage at ~1410px (`compact`), 2000px (`wide`) and ~2340px (`extra-wide`),
 * shifting the same float narrower/wider for users who opt in.
 *
 * `extra-wide` is capped at 2200px rather than higher for a specific reason: at
 * a 2400px ceiling the clamp only engaged at ~2553px, so a common 2560px
 * display rendered the panel at 2400px with just ~160px of total gutter (~80px
 * a side) — the centered float degenerating into effectively full-bleed on the
 * very hardware the preset exists for. At 2200px the ceiling engages at
 * ~2340px, so 2560px caps properly and keeps ~360px of total gutter. Nothing
 * functional was lost: the widest layout here needs ~1440px, so 2200px still
 * leaves ~760px of headroom, and the centre column exceeds its own readable
 * measure long before the ceiling.
 */
export const WORKSPACE_WIDTHS: Record<WorkspaceWidth, string> = {
  compact: 'clamp(960px, 78vw, 1100px)',
  comfortable: 'clamp(960px, 85vw, 1500px)',
  wide: 'clamp(960px, 90vw, 1800px)',
  'extra-wide': 'clamp(960px, 94vw, 2200px)',
};

export const DEFAULT_APPEARANCE: AppearanceSettings = {
  uiFont: UI_FONT_BUNDLED,
  uiFontSize: SIZE_LIMITS.ui.default,
  codeFont: 'jetbrains-mono',
  codeFontSize: SIZE_LIMITS.code.default,
  terminalFont: 'jetbrains-mono',
  terminalFontSize: SIZE_LIMITS.terminal.default,
  cardFont: CARD_FONT_BUNDLED,
  cardFontSize: SIZE_LIMITS.card.default,
  sidebarIconSize: 'small',
  workspaceWidth: 'comfortable',
  density: 'comfortable',
  showVersion: true,
  skin: DEFAULT_SKIN_ID,
  labelCustom: true,
  labelAi: true,
  labelState: true,
  backgroundGlyphs: 'auto',
};

/**
 * The skin for stored values. A known `skin` wins; otherwise a card style stored
 * before skins existed picks the matching one; otherwise the default.
 */
export function migrateSkin(skin: string | undefined, cardStyle: string | undefined): SkinId {
  if (isSkinId(skin) || !cardStyle) return resolveSkin(skin).id;
  return cardStyle === 'tarot' ? 'tarot' : 'ledger';
}

/** Resolve a background glyph setting, falling back to the default for unknown values. */
export function resolveBackgroundGlyphs(value: string): BackgroundGlyphs {
  return (BACKGROUND_GLYPHS as readonly string[]).includes(value)
    ? (value as BackgroundGlyphs)
    : DEFAULT_APPEARANCE.backgroundGlyphs;
}

/** The glyph set actually drawn: `auto` becomes the skin's own set. */
export function effectiveGlyphSet(setting: BackgroundGlyphs, skinGlyphs: GlyphSet): GlyphSet {
  return setting === 'auto' ? skinGlyphs : setting;
}

/** Resolve a density, falling back to the default for unknown values. */
export function resolveDensity(value: string): Density {
  return (DENSITIES as readonly string[]).includes(value)
    ? (value as Density)
    : DEFAULT_APPEARANCE.density;
}

/** Resolve a sidebar icon size, falling back to the default for unknown values. */
export function resolveSidebarIconSize(value: string): SidebarIconSize {
  return value in SIDEBAR_ICON_SIZES
    ? (value as SidebarIconSize)
    : DEFAULT_APPEARANCE.sidebarIconSize;
}

/** Resolve a workspace width, falling back to the default for unknown values. */
export function resolveWorkspaceWidth(value: string): WorkspaceWidth {
  return value in WORKSPACE_WIDTHS
    ? (value as WorkspaceWidth)
    : DEFAULT_APPEARANCE.workspaceWidth;
}

/** Resolve a font id within a group to its CSS font-family stack. */
export function resolveFontStack(group: FontGroup, id: string): string {
  const options = FONT_GROUPS[group];
  const match = options.find((f) => f.id === id);
  if (match) return match.stack;
  const fallbackId = DEFAULT_APPEARANCE[`${group}Font` as const];
  return options.find((f) => f.id === fallbackId)?.stack ?? options[0].stack;
}

/** Clamp a size to its group's allowed range. */
export function clampFontSize(group: FontGroup, size: number): number {
  const { min, max, default: def } = SIZE_LIMITS[group];
  if (!Number.isFinite(size)) return def;
  return Math.min(max, Math.max(min, Math.round(size)));
}

/**
 * Apply the UI and code/output appearance to the document root via CSS custom
 * properties. The terminal surface is applied separately by the XTerminal
 * component (xterm.js needs an explicit numeric size + a re-fit).
 */
export function applyAppearanceToDOM(settings: AppearanceSettings): void {
  const root = document.documentElement;
  root.style.setProperty('--arc-ui-font', resolveFontStack('ui', settings.uiFont));
  root.style.setProperty('--font-size', `${clampFontSize('ui', settings.uiFontSize)}px`);
  root.style.setProperty('--arc-code-font', resolveFontStack('code', settings.codeFont));
  root.style.setProperty('--arc-code-font-size', `${clampFontSize('code', settings.codeFontSize)}px`);
  root.style.setProperty('--arc-card-font', resolveFontStack('card', settings.cardFont));
  root.style.setProperty('--arc-card-font-size', `${clampFontSize('card', settings.cardFontSize)}px`);

  const icon = SIDEBAR_ICON_SIZES[resolveSidebarIconSize(settings.sidebarIconSize)];
  root.style.setProperty('--arc-dock-item', `${icon.item}px`);
  root.style.setProperty('--arc-dock-icon', `${icon.icon}px`);

  root.style.setProperty('--arc-workspace-max', WORKSPACE_WIDTHS[resolveWorkspaceWidth(settings.workspaceWidth)]);

  root.dataset.density = resolveDensity(settings.density);
  root.dataset.skin = resolveSkin(settings.skin).id;
}
