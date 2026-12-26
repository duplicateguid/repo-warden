import type { RGB } from '../components/BackgroundAnimation';
import { DEFAULT_SKIN_ID, SKINS } from '../skins/registry';

export interface ArcanumTheme {
  id: string;
  label: string;
  description: string;

  // ── UI tokens (set as CSS custom properties) ──────────────────────────
  bgDeep: string;
  bgAlt: string;
  bgSurface: string;
  bgHover: string;
  border: string;
  textMuted: string;
  textSecondary: string;
  textPrimary: string;
  accentBlue: string;
  accentCyan: string;
  accentPurple: string;
  accentGreen: string;
  accentGold: string;
  accentRed: string;
  accentOrange: string;
  accentTeal: string;
  accentBright: string;

  // Page gradient endpoints
  gradientFrom: string;
  gradientVia: string;
  gradientTo: string;

  // Floating sheet glow
  sheetGlowFrom: string;
  sheetGlowTo: string;

  // ── Background animation palette ──────────────────────────────────────
  animBase: RGB[];
  animAccent: RGB[];

  // Light mode flag (default false — most themes are dark)
  light?: boolean;
}

// ── Theme builder ─────────────────────────────────────────────────────────

/** Identity metadata for a theme (everything that isn't a colour value). */
interface ThemeMeta {
  id: string;
  label: string;
  description: string;
  light?: boolean;
}

/**
 * Positional colour palette, ordered to match the UI-token fields of
 * {@link ArcanumTheme} (bgDeep → sheetGlowTo). Keeping each theme as a compact
 * array of values — rather than a fully-keyed object literal — avoids seven
 * near-identical block definitions.
 */
type ThemePalette = readonly [
  bgDeep: string,
  bgAlt: string,
  bgSurface: string,
  bgHover: string,
  border: string,
  textMuted: string,
  textSecondary: string,
  textPrimary: string,
  accentBlue: string,
  accentCyan: string,
  accentPurple: string,
  accentGreen: string,
  accentGold: string,
  accentRed: string,
  accentOrange: string,
  accentTeal: string,
  accentBright: string,
  gradientFrom: string,
  gradientVia: string,
  gradientTo: string,
  sheetGlowFrom: string,
  sheetGlowTo: string,
];

/** Zip a positional palette + animation colours into a full ArcanumTheme. */
export function makeTheme(
  meta: ThemeMeta,
  palette: ThemePalette,
  animBase: RGB[],
  animAccent: RGB[],
): ArcanumTheme {
  const [
    bgDeep, bgAlt, bgSurface, bgHover, border,
    textMuted, textSecondary, textPrimary,
    accentBlue, accentCyan, accentPurple, accentGreen, accentGold,
    accentRed, accentOrange, accentTeal, accentBright,
    gradientFrom, gradientVia, gradientTo,
    sheetGlowFrom, sheetGlowTo,
  ] = palette;
  return {
    ...meta,
    bgDeep, bgAlt, bgSurface, bgHover, border,
    textMuted, textSecondary, textPrimary,
    accentBlue, accentCyan, accentPurple, accentGreen, accentGold,
    accentRed, accentOrange, accentTeal, accentBright,
    gradientFrom, gradientVia, gradientTo,
    sheetGlowFrom, sheetGlowTo,
    animBase, animAccent,
  };
}

// ── Theme definitions ─────────────────────────────────────────────────────

/*
 * The text ramp (`textMuted` → `textSecondary` → `textPrimary`) is a contract,
 * not decoration. PRODUCT.md sets a hard floor of 4.5:1 for body text against
 * its actual surface, and `textMuted` is used for compact row metadata — labels
 * that users scan to understand status at a glance.
 * Every tier therefore clears 4.5:1 against `bgDeep`, `bgAlt`, `bgSurface` *and*
 * `bgHover` in every theme, and the tiers stay ≥0.04 apart on the OKLab lightness
 * axis so the hierarchy survives the higher floor. `themes.contrast.test.ts`
 * asserts both halves of that; raising or dimming any value here without
 * re-checking it will fail the suite.
 *
 * `bgHover` is in that list for a reason that is easy to miss. A hovered row
 * brightens its ink to `textPrimary`, so it looks as though the dimmer tiers
 * never meet the hover surface — but rows can declare `textMuted` on a label
 * span itself, and an explicit declaration beats an inherited one. Those
 * labels keep their muted colour while the background lightens under them, so
 * `bgHover` is the *lightest* surface the ramp has to survive, and it is what
 * sets the floor for `textMuted` in every dark theme. Fixing that by flattening
 * `bgHover` toward `bgSurface` would only trade a legibility bug for an
 * invisible hover state, so the suite pins that step too.
 *
 * Historically `textMuted` was a *ghosting* value (2.35:1 at worst) that only
 * suited dividers and receding glyphs. It was lifted per-theme by blending the
 * original toward that theme's own `textSecondary`, which keeps each palette's
 * hue relationship intact instead of substituting a generic grey.
 *
 * Accents carry two different floors, on purpose. Every accent clears the 3:1
 * non-text floor on all four surfaces, which covers its use as dots, borders and
 * glyphs. The accents that are also rendered as *foreground text* — blue, cyan,
 * purple, green, gold, red and orange (button labels, error copy, status labels,
 * the "Prune stale" worktree action and every link in rendered prose) —
 * additionally clear the 4.5:1 body-text floor on the three content surfaces text
 * lands on (bgDeep, bgAlt, bgSurface). teal and bright are never used as text, so
 * they carry only the 3:1 floor. That "which accents are text" set is NOT hand-
 * maintained: `themes.contrast.test.ts` derives it at runtime by scanning the
 * component sources for `text-[var(--arc-accent-*)]` (and inline `color:` uses), so
 * a newly-added `text-[var(--arc-accent-teal)]` pulls teal into the 4.5:1 floor and
 * fails the suite until the token is lifted or the call site moves to ink. Orange
 * earns the text floor via the app-wide "Prune stale" label in
 * RepoDetailContent.tsx. The token is app-wide, so its blast radius is too;
 * the since-removed nord and obligatory-light orange were
 * lifted to clear it.
 *
 * Where an accent had to be lifted to reach a floor it was re-lit in linear light,
 * which raises luminance without moving hue, so a red still reads as the same red
 * rather than drifting toward orange. The one exception was the since-removed gruvbox-dark's red: it
 * sits at the sRGB gamut edge, so scaling its luminance clips the red channel and
 * shifts the hue ~5° toward orange — past the signal-hue guard. It was instead
 * lifted by holding its frozen baseline hue and adding just enough luminance to
 * clear the floor. `themes.contrast.test.ts` asserts both floors and pins every
 * signal hue; raising a value here without re-checking it will fail the suite.
 *
 * A few of these lifts were then nudged a little further past the text floor — not
 * to clear contrast, but to keep StatusDot's fills separable in greyscale. The dots
 * (cues.tsx) carry status on shape *and* colour; two fills landing on the same
 * luminance would lean the whole load onto shape. cues.tsx paints five distinct fills
 * — accentBlue, accentPurple, accentGreen, accentGold and textMuted — and the lift
 * collapsed two pairs: obligatory-light gold/green went luminance-identical, and
 * lifting accentBlue for the text floor collapsed blue/purple in nord (since removed) and arcanum.
 * So obligatory-light's gold was darkened past its own text floor (to ~4.9:1) — which
 * in a light theme both raises its contrast and reopens the gap to green — and nord
 * and arcanum blue were brightened past 4.5:1 (holding hue and chroma) to pull them
 * off purple. Every pair now clears the smallest greyscale gap the real five-fill set
 * shipped (obligatory-light green/gold, 0.00393). That guard lives in the test file,
 * where the fill set is *derived* from cues.tsx rather than hand-mirrored.
 */

const tokyoNight = makeTheme(
  { id: 'tokyo-night', label: 'Tokyo Night', description: 'Dark indigo with cyan & purple accents' },
  ['#1a1b26', '#1f2335', '#24283b', '#343b58', '#414868', '#9ba5d3', '#afb7de', '#c0caf5', '#7aa2f7', '#7dcfff', '#bb9af7', '#9ece6a', '#e0af68', '#f7768e', '#ff9e64', '#73daca', '#2ac3de', '#1a1b26', '#24283b', '#1a1b26', '#7dcfff', '#bb9af7'],
  [[125, 207, 255], [122, 162, 247], [187, 154, 247]],
  [[247, 118, 142], [255, 158, 100], [224, 175, 104]],
);

const neonArcana = makeTheme(
  { id: 'neon-arcana', label: 'Neon Arcana', description: 'Near-black with vivid violet, cyan & magenta' },
  ['#07060f', '#0c0a1a', '#120e26', '#221a47', '#3a2c78', '#a79ed4', '#c6bfee', '#f4f1ff', '#4d7dff', '#00e5ff', '#c873ff', '#3dff9a', '#ffc233', '#ff4f8b', '#ff8a3d', '#1de9c3', '#ff3df0', '#07060f', '#120e26', '#07060f', '#00e5ff', '#c873ff'],
  [[200, 115, 255], [0, 229, 255], [77, 125, 255]],
  [[255, 79, 139], [255, 194, 51], [61, 255, 154]],
);

const emberObsidian = makeTheme(
  { id: 'ember-obsidian', label: 'Ember & Obsidian', description: 'Black glass lit by ember orange, amber & jade' },
  ['#0b0a09', '#110f0d', '#181512', '#2e261f', '#4d3d2e', '#a89a88', '#d2c5b3', '#fff6ea', '#6bb6ff', '#3fd6e0', '#a568ff', '#35e0a1', '#ffc233', '#ff5a4d', '#ff7a1a', '#2fd0b8', '#ff9a1a', '#0b0a09', '#181512', '#0b0a09', '#ff7a1a', '#ffc233'],
  [[255, 122, 26], [255, 194, 51], [165, 104, 255]],
  [[255, 90, 77], [53, 224, 161], [107, 182, 255]],
);

const synthwave = makeTheme(
  { id: 'synthwave', label: 'Synthwave', description: 'Neon pink & cyan on midnight purple' },
  ['#262335', '#241b2f', '#2a2139', '#3b2f5c', '#495495', '#aba1cc', '#c8c0e3', '#f2ecff', '#7b9dff', '#36f9f6', '#ff7edb', '#72f1b8', '#fede5d', '#ff535c', '#ff8b39', '#03edf9', '#ff7edb', '#262335', '#2a2139', '#262335', '#36f9f6', '#ff7edb'],
  [[255, 126, 219], [54, 249, 246], [123, 157, 255]],
  [[254, 222, 93], [255, 139, 57], [114, 241, 184]],
);

const rosePine = makeTheme(
  { id: 'rose-pine', label: 'Rosé Pine', description: 'Natural dark with rosy & gold warmth' },
  ['#191724', '#1f1d2e', '#26233a', '#393552', '#524f67', '#a39ebf', '#c1bcdf', '#e0def4', '#9ccfd8', '#9ccfd8', '#c4a7e7', '#4596b5', '#f6c177', '#eb6f92', '#ebbcba', '#9ccfd8', '#9ccfd8', '#191724', '#26233a', '#191724', '#9ccfd8', '#c4a7e7'],
  [[156, 207, 216], [196, 167, 231], [235, 111, 146]],
  [[246, 193, 119], [235, 188, 186], [49, 116, 143]],
);

const arcanum = makeTheme(
  { id: 'arcanum', label: 'Arcanum', description: 'Fantasy D&D — dragon gold & arcane sigils' },
  ['#110f0b', '#1a1610', '#28221a', '#3a3128', '#564a38', '#a89984', '#c7baa1', '#e6dbc6', '#7186ff', '#8fb8c4', '#9b6dff', '#5da863', '#d4a843', '#ef5640', '#cc7832', '#5ca8a0', '#d4a843', '#110f0b', '#28221a', '#110f0b', '#d4a843', '#9b6dff'],
  [[107, 127, 242], [212, 168, 67], [155, 109, 255]],
  [[196, 69, 51], [204, 120, 50], [93, 168, 99]],
);

const obligatoryLight = makeTheme(
  { id: 'obligatory-light', label: 'Obligatory Light Theme', description: 'For when the dungeon gets too dark', light: true },
  ['#e8e6e1', '#dfddd8', '#f0eeea', '#d5d3ce', '#b8b5ae', '#5d5a55', '#3d3b37', '#1a1917', '#2855cc', '#0c6a84', '#6d28d9', '#116f35', '#865005', '#b91c1c', '#ac3a0d', '#0f766e', '#0e7490', '#e8e6e1', '#f0eeea', '#e8e6e1', '#2855cc', '#6d28d9'],
  [[40, 85, 204], [14, 116, 144], [109, 40, 217]],
  [[185, 28, 28], [194, 65, 12], [21, 128, 61]],
);

// ── Exports ───────────────────────────────────────────────────────────────

const BUILTIN_THEMES = {
  'tokyo-night': tokyoNight,
  'neon-arcana': neonArcana,
  'ember-obsidian': emberObsidian,
  'synthwave': synthwave,
  'rose-pine': rosePine,
  'arcanum': arcanum,
  'obligatory-light': obligatoryLight,
} satisfies Record<string, ArcanumTheme>;

export type ThemeId = keyof typeof BUILTIN_THEMES;

export const THEMES: Record<string, ArcanumTheme> = BUILTIN_THEMES;

export const THEME_IDS = Object.keys(THEMES);
/** The default skin's own theme, so a new default skin brings its theme with it. */
export const DEFAULT_THEME_ID: ThemeId = SKINS[DEFAULT_SKIN_ID].defaultTheme;

/**
 * Map of CSS variable name → ArcanumTheme property key.
 *
 * Exported so tests can resolve a `--arc-*` name to its real per-theme value
 * without restating the mapping. Duplicating it would let the copy drift as
 * tokens are added, which is exactly the kind of silent staleness a contrast
 * sweep is supposed to catch rather than contain.
 */
export const CSS_VAR_MAP: readonly (readonly [string, keyof ArcanumTheme])[] = [
  ['--arc-bg-deep', 'bgDeep'],
  ['--arc-bg-alt', 'bgAlt'],
  ['--arc-bg-surface', 'bgSurface'],
  ['--arc-bg-hover', 'bgHover'],
  ['--arc-border', 'border'],
  ['--arc-text-muted', 'textMuted'],
  ['--arc-text-secondary', 'textSecondary'],
  ['--arc-text-primary', 'textPrimary'],
  ['--arc-accent-blue', 'accentBlue'],
  ['--arc-accent-cyan', 'accentCyan'],
  ['--arc-accent-purple', 'accentPurple'],
  ['--arc-accent-green', 'accentGreen'],
  ['--arc-accent-gold', 'accentGold'],
  ['--arc-accent-red', 'accentRed'],
  ['--arc-accent-orange', 'accentOrange'],
  ['--arc-accent-teal', 'accentTeal'],
  ['--arc-accent-bright', 'accentBright'],
  ['--arc-gradient-from', 'gradientFrom'],
  ['--arc-gradient-via', 'gradientVia'],
  ['--arc-gradient-to', 'gradientTo'],
  ['--arc-sheet-glow-from', 'sheetGlowFrom'],
  ['--arc-sheet-glow-to', 'sheetGlowTo'],
];

/** Apply the given theme's CSS custom properties to the document root. */
export function applyThemeToDOM(theme: ArcanumTheme): void {
  const root = document.documentElement;
  for (const [varName, propKey] of CSS_VAR_MAP) {
    root.style.setProperty(varName, theme[propKey] as string);
  }
  root.dataset.theme = theme.id;

  // Toggle dark class for shadcn/Tailwind dark variant support.
  if (theme.light) {
    root.classList.remove('dark');
  } else {
    root.classList.add('dark');
  }
}

/** Remove theme custom properties from the document root. */
export function clearThemeFromDOM(): void {
  const root = document.documentElement;
  for (const [varName] of CSS_VAR_MAP) {
    root.style.removeProperty(varName);
  }
  delete root.dataset.theme;
}
