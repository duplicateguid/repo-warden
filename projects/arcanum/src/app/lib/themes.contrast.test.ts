// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { readAppStyles } from '../../testing/appStylesFixture';
import { collectSources, jsxElementAt, rendersWords, stripComments } from '../../testing/jsxScan';
import { THEMES, type ArcanumTheme } from './themes';
import {
  contrastRatio,
  hueDistance,
  oklchChroma,
  oklchHue,
  perceptualLightness,
} from '../../testing/contrast';

/**
 * Contrast regression guard: turns the accessibility floor of PRODUCT.md into
 * assertions for every theme. Body text owes ≥4.5:1 against its actual surface,
 * large text and non-text indicators ≥3:1. ADR 025 has the reasons for the floors.
 */

/** WCAG AA small-text floor. Everything the user reads must clear this. */
const SMALL_TEXT_FLOOR = 4.5;
/** WCAG AA large-text / non-text (UI component & graphical object) floor. */
const LARGE_TEXT_FLOOR = 3;
/**
 * Minimum OKLab lightness gap between adjacent text tiers. Raising a floor is
 * only half the job: if the tiers converge the surface reads as one flat wash
 * and the hierarchy that made it scannable is gone.
 */
const MIN_TIER_GAP = 0.04;
/**
 * Minimum OKLab lightness step between a surface and its hover state. Lower than
 * MIN_TIER_GAP on purpose, to fit the subtlest palettes. It stops `bgHover` from
 * being flattened into `bgSurface` to dodge a contrast failure.
 */
const MIN_HOVER_STEP = 0.03;

/**
 * Every surface that text can land on, `bgHover` included. A hovered row brightens
 * its own ink, but a child that declares a dimmer tier keeps it:
 *
 *   <button class="hover:bg-[bgHover] hover:text-[textPrimary]">
 *     <span class="text-[textMuted]">STATUS</span>
 *
 * So every tier is asserted against every surface.
 */
const CONTENT_SURFACES = ['bgDeep', 'bgAlt', 'bgSurface', 'bgHover'] as const satisfies readonly (keyof ArcanumTheme)[];

/** Text roles, dimmest first. `--arc-text-tertiary` is a CSS alias of `textMuted`. */
const TEXT_TOKENS = ['textMuted', 'textSecondary', 'textPrimary'] as const satisfies readonly (keyof ArcanumTheme)[];

/** Accents used for badges, glyphs, status dots and inline emphasis. */
const ACCENT_TOKENS = [
  'accentBlue', 'accentCyan', 'accentPurple', 'accentGreen',
  'accentGold', 'accentRed', 'accentOrange', 'accentTeal', 'accentBright',
] as const satisfies readonly (keyof ArcanumTheme)[];

const themes = Object.values(THEMES);

/** Every (theme, text token, content surface) triple, flattened for `it.each`. */
const textOnContent = themes.flatMap((theme) =>
  TEXT_TOKENS.flatMap((token) =>
    CONTENT_SURFACES.map((surface) => ({
      theme: theme.id,
      token,
      surface,
      fg: theme[token] as string,
      bg: theme[surface] as string,
    })),
  ),
);

const accentOnContent = themes.flatMap((theme) =>
  ACCENT_TOKENS.flatMap((token) =>
    CONTENT_SURFACES.map((surface) => ({
      theme: theme.id,
      token,
      surface,
      fg: theme[token] as string,
      bg: theme[surface] as string,
    })),
  ),
);

describe('theme text ramp clears the WCAG AA small-text floor', () => {
  it.each(textOnContent)(
    '$theme: $token on $surface is at least 4.5:1',
    ({ fg, bg }) => {
      expect(contrastRatio(fg, bg)).toBeGreaterThanOrEqual(SMALL_TEXT_FLOOR);
    },
  );

  it.each(themes.map((t) => ({ theme: t.id, fg: t.textMuted, bg: t.bgHover })))(
    '$theme: textMuted stays readable on bgHover (row labels)',
    ({ fg, bg }) => {
      // Compact row labels declare textMuted on the span itself, so they keep it while
      // the row's hover background lightens.
      expect(contrastRatio(fg, bg)).toBeGreaterThanOrEqual(SMALL_TEXT_FLOOR);
    },
  );
});

describe('theme accents clear the WCAG AA non-text floor', () => {
  it.each(accentOnContent)(
    '$theme: $token on $surface is at least 3:1',
    ({ fg, bg }) => {
      expect(contrastRatio(fg, bg)).toBeGreaterThanOrEqual(LARGE_TEXT_FLOOR);
    },
  );
});

/**
 * Accents used as foreground *text* owe 4.5:1. Keep this matrix apart from the 3:1
 * one above, which covers accents as dots, borders and glyphs on all four surfaces:
 * no accent reaches 4.5:1 on `bgHover` in every theme, and 3:1 is too little for a label.
 *
 * Which accents are text is derived from the sources, never listed. The scan finds
 * `text-[var(--arc-accent-NAME)]` and `color: 'var(--arc-accent-NAME)'` in src/app
 * and packages; `backgroundColor`, `border-*` and `bg-*` are non-text uses. Themes
 * are app-wide, so one use anywhere raises the floor of that accent.
 */
const TEXT_ACCENT_SOURCE_ROOTS = ['src/app', 'packages/ui/src', 'packages/utils/src'];


/** Ways an accent is rendered as foreground *text* (backgroundColor/border/bg- excluded). */
const TEXT_ACCENT_USE_PATTERNS = [
  /text-\[var\(\s*--arc-accent-([a-z]+)\s*\)/g,
  /(?:^|[^a-zA-Z-])color:\s*['"]?var\(\s*--arc-accent-([a-z]+)\s*\)/g,
];


/** Every source file the accent-text scan looks at, per root. */
function textAccentSources(): { root: string; files: string[] }[] {
  return TEXT_ACCENT_SOURCE_ROOTS.map((root) => ({
    root,
    files: collectSources(resolve(process.cwd(), root)),
  }));
}

function deriveTextAccentTokensFrom(files: string[]): (keyof ArcanumTheme)[] {
  const names = new Set<string>();
  for (const file of files) {
    const src = stripComments(readFileSync(file, 'utf8'));
    for (const pattern of TEXT_ACCENT_USE_PATTERNS) {
      for (const match of src.matchAll(pattern)) {
        names.add(`accent${match[1][0].toUpperCase()}${match[1].slice(1)}`);
      }
    }
  }
  // Intersect with the real accent slots (drops any unknown/typo'd var name) and keep
  // ACCENT_TOKENS' order so `it.each` titles are stable.
  return ACCENT_TOKENS.filter((token) => names.has(token));
}

const ALL_TEXT_ACCENT_FILES = textAccentSources().flatMap((r) => r.files);

const TEXT_ACCENT_TOKENS = deriveTextAccentTokensFrom(ALL_TEXT_ACCENT_FILES);

/**
 * Accents still used as text somewhere in the app. Remove one whose last text use
 * was fixed; do not keep a defect to satisfy this list. That the scan itself works
 * is what the tests below check: every root yields files, and the repository
 * components are reached.
 */
const EXPECTED_TEXT_ACCENTS = [
  'accentBlue', 'accentCyan', 'accentPurple', 'accentGreen', 'accentGold', 'accentRed',
] as const satisfies readonly (keyof ArcanumTheme)[];

/**
 * Surfaces accent-coloured *text* is laid on.
 *
 * `bgHover` is conditional, since no accent clears 4.5:1 there in every theme. A
 * token owes it exactly when some element paints words in it inside a hovered
 * container, which is derived from the sources. No element does so today.
 */
const STATIC_TEXT_SURFACES = ['bgDeep', 'bgAlt', 'bgSurface'] as const satisfies readonly (keyof ArcanumTheme)[];

/** An element that paints `--arc-bg-hover` behind its subtree (alpha suffix included). */
const HOVER_SURFACE_CLASS = /hover:bg-\[var\(--arc-bg-hover\)\](?:\/\d+)?/g;
const ACCENT_TEXT_CLASS = /(?:hover:)?text-\[var\(--arc-accent-([a-z]+)\)\]/g;

/** Accent tokens painted as *words* inside a `--arc-bg-hover` container, per source. */
export function hoverContextTextAccents(src: string): { token: keyof ArcanumTheme; snippet: string }[] {
  const clean = stripComments(src);
  const found: { token: keyof ArcanumTheme; snippet: string }[] = [];
  for (const container of clean.matchAll(HOVER_SURFACE_CLASS)) {
    const scope = jsxElementAt(clean, container.index);
    if (!scope) continue;
    const from = clean.lastIndexOf('<', container.index);
    const region = clean.slice(from, scope.end);
    for (const use of region.matchAll(ACCENT_TEXT_CLASS)) {
      const carrier = jsxElementAt(region, use.index);
      if (!carrier || !rendersWords(carrier.inner)) continue;
      found.push({
        token: `accent${use[1][0].toUpperCase()}${use[1].slice(1)}` as keyof ArcanumTheme,
        snippet: region.slice(Math.max(0, use.index - 40), use.index + 60).replace(/\s+/g, ' '),
      });
    }
  }
  return found;
}

function deriveHoverContextAccents(): { token: keyof ArcanumTheme; where: string }[] {
  const out: { token: keyof ArcanumTheme; where: string }[] = [];
  for (const root of TEXT_ACCENT_SOURCE_ROOTS) {
    for (const file of collectSources(resolve(process.cwd(), root))) {
      for (const hit of hoverContextTextAccents(readFileSync(file, 'utf8'))) {
        out.push({ token: hit.token, where: `${file}: …${hit.snippet}…` });
      }
    }
  }
  return out;
}

const HOVER_CONTEXT_USES = deriveHoverContextAccents();
const HOVER_CONTEXT_TOKENS = new Set(HOVER_CONTEXT_USES.map((u) => u.token));

/** Surfaces a given text accent must clear, `bgHover` included only when it is used there. */
function surfacesFor(token: keyof ArcanumTheme): (keyof ArcanumTheme)[] {
  return HOVER_CONTEXT_TOKENS.has(token)
    ? [...STATIC_TEXT_SURFACES, 'bgHover']
    : [...STATIC_TEXT_SURFACES];
}

const textAccentOnContent = themes.flatMap((theme) =>
  TEXT_ACCENT_TOKENS.flatMap((token) =>
    surfacesFor(token).map((surface) => ({
      theme: theme.id,
      token,
      surface,
      fg: theme[token] as string,
      bg: theme[surface] as string,
    })),
  ),
);

describe('theme accents used as text clear the WCAG AA small-text floor', () => {
  it('derives the text-accent set from source and finds a non-empty set', () => {
    // A regex that silently matches nothing would assert zero cases and look green.
    expect(TEXT_ACCENT_TOKENS.length).toBeGreaterThan(0);
  });

  it.each(TEXT_ACCENT_SOURCE_ROOTS)('scans a non-empty file set under %s', (root) => {
    // A root that resolves to no files (a moved directory, a changed extension filter)
    // makes every assertion below pass by covering nothing.
    const entry = textAccentSources().find((r) => r.root === root);
    expect(entry?.files.length ?? 0).toBeGreaterThan(0);
  });

  it('finds accent text in repository components', () => {
    const components = ALL_TEXT_ACCENT_FILES.filter((f) => f.includes('components'));
    expect(deriveTextAccentTokensFrom(components).length).toBeGreaterThan(0);
  });

  it('covers every accent still used as text somewhere in the app', () => {
    for (const token of EXPECTED_TEXT_ACCENTS) {
      expect(TEXT_ACCENT_TOKENS).toContain(token);
    }
  });

  it('no accent is painted as words inside a --arc-bg-hover container', () => {
    // Not a style rule: no accent clears 4.5:1 on bgHover in all seven themes (best is
    // gold at 4.44), so any hit here is an AA failure with no palette escape.
    expect(HOVER_CONTEXT_USES.map((u) => u.where)).toEqual([]);
  });

  it('detects a word-bearing accent inside a hovered container', () => {
    // Guards the guard: a scan that silently matched nothing would assert an empty set
    // above and look green. This is the exact nested-label shape being guarded.
    const hits = hoverContextTextAccents(
      `<div className="hover:bg-[var(--arc-bg-hover)]">
         <span className="text-[var(--arc-accent-red)]">Delete</span>
       </div>`,
    );
    expect(hits.map((h) => h.token)).toEqual(['accentRed']);
  });

  it('detects the accent when the hovered element colours its own label', () => {
    const hits = hoverContextTextAccents(
      `<button className="hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-accent-cyan)]">Reply in thread</button>`,
    );
    expect(hits.map((h) => h.token)).toEqual(['accentCyan']);
  });

  it.each([
    ['a self-closing icon', '<div className="hover:bg-[var(--arc-bg-hover)]"><Loader2 className="text-[var(--arc-accent-cyan)]" /></div>'],
    ['an icon-only button', '<button className="hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-accent-cyan)]"><Link2 className="h-3 w-3" /></button>'],
    ['a ternary between two icons', '<button className="hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-accent-red)]">{busy ? <Loader2 className="h-4" /> : <Trash2 className="h-4" />}</button>'],
    ['an emoji glyph', '<button className="hover:bg-[var(--arc-bg-hover)]"><span className="text-[var(--arc-accent-cyan)]">\u{1F4E6}</span></button>'],
  ])('treats %s as a 3:1 graphic, not a label', (_label, src) => {
    expect(hoverContextTextAccents(src)).toEqual([]);
  });

  it('reads dynamic content as words', () => {
    // `{v.cve}` renders text even though the source holds no letters between the tags.
    const hits = hoverContextTextAccents(
      `<tr className="hover:bg-[var(--arc-bg-hover)]"><td><span className="text-[var(--arc-accent-green)]">{v.fixedIn}</span></td></tr>`,
    );
    expect(hits.map((h) => h.token)).toEqual(['accentGreen']);
  });

  it('does not reach into a sibling of the hovered element', () => {
    const hits = hoverContextTextAccents(
      `<div><p className="hover:bg-[var(--arc-bg-hover)]">row</p><p className="text-[var(--arc-accent-red)]">error</p></div>`,
    );
    expect(hits).toEqual([]);
  });

  it.each(textAccentOnContent)(
    '$theme: $token as text on $surface is at least 4.5:1',
    ({ fg, bg }) => {
      expect(contrastRatio(fg, bg)).toBeGreaterThanOrEqual(SMALL_TEXT_FLOOR);
    },
  );
});

describe('theme text ramp keeps its tiers distinct', () => {
  it.each(themes.map((t) => ({ theme: t.id, muted: t.textMuted, secondary: t.textSecondary, primary: t.textPrimary })))(
    '$theme: muted < secondary < primary with a visible gap between each',
    ({ muted, secondary, primary }) => {
      const [lMuted, lSecondary, lPrimary] = [muted, secondary, primary].map(perceptualLightness);
      expect(Math.abs(lSecondary - lMuted)).toBeGreaterThanOrEqual(MIN_TIER_GAP);
      expect(Math.abs(lPrimary - lSecondary)).toBeGreaterThanOrEqual(MIN_TIER_GAP);
      // Monotonic in the same direction: light themes darken, dark themes brighten.
      expect(Math.sign(lSecondary - lMuted)).toBe(Math.sign(lPrimary - lSecondary));
    },
  );
});

/**
 * The cheap way to fix a contrast failure on `bgHover` is to slide it toward
 * `bgSurface`, which leaves a hover state nobody can see. This pins the step.
 */
describe('hover surface stays a visible affordance', () => {
  it.each(themes.map((t) => ({ theme: t.id, surface: t.bgSurface, hover: t.bgHover })))(
    '$theme: bgHover is perceptibly distinct from bgSurface',
    ({ surface, hover }) => {
      const delta = Math.abs(perceptualLightness(hover) - perceptualLightness(surface));
      expect(delta).toBeGreaterThanOrEqual(MIN_HOVER_STEP);
    },
  );
});

describe('focus ring survives every theme', () => {
  const themeCss = readAppStyles();

  it('drives :focus-visible from the themed --ring token, not a fixed accent', () => {
    expect(themeCss).toContain('outline: 2px solid var(--ring);');
    expect(themeCss).not.toContain('outline: 2px solid var(--arc-accent-cyan);');
  });

  it('resolves --ring to the active theme ink in both colour modes', () => {
    const declarations = themeCss.match(/^\s*--ring:.*$/gm) ?? [];
    expect(declarations).toHaveLength(2);
    for (const declaration of declarations) {
      expect(declaration).toContain('var(--arc-text-primary');
    }
  });

  it.each(themes.flatMap((theme) =>
    (['bgDeep', 'bgAlt', 'bgSurface', 'bgHover'] as const).map((surface) => ({
      theme: theme.id,
      surface,
      ring: theme.textPrimary,
      bg: theme[surface],
    })),
  ))('$theme: ring on $surface is at least 3:1', ({ ring, bg }) => {
    expect(contrastRatio(ring, bg)).toBeGreaterThanOrEqual(LARGE_TEXT_FLOOR);
  });

  it.each(themes.map((theme) => ({ theme: theme.id, value: theme })))(
    '$theme: ring never matches an accent a focused control already wears',
    ({ value }) => {
      const accents = ACCENT_TOKENS.map((token) => (value[token] as string).toLowerCase());
      expect(accents).not.toContain(value.textPrimary.toLowerCase());
    },
  );
});

/**
 * Signal accents must keep their hue: a red that drifts toward orange weakens the
 * error signal it exists to carry.
 *
 * The baseline is each palette's *original upstream* colour. Lightness may change,
 * hue may not: change a baseline only when the palette's identity does, never to
 * make a contrast failure go away. Baselines are per theme because the "green" of
 * `rose-pine` is a pine teal at ~228°.
 */
const SIGNAL_HUE_BASELINE: Record<string, { accentRed: string; accentGreen: string }> = {
  'tokyo-night': { accentRed: '#f7768e', accentGreen: '#9ece6a' },
  'neon-arcana': { accentRed: '#ff4f8b', accentGreen: '#3dff9a' },
  'ember-obsidian': { accentRed: '#ff5a4d', accentGreen: '#35e0a1' },
  synthwave: { accentRed: '#fe4450', accentGreen: '#72f1b8' },
  'rose-pine': { accentRed: '#eb6f92', accentGreen: '#31748f' },
  arcanum: { accentRed: '#c44533', accentGreen: '#5da863' },
  'obligatory-light': { accentRed: '#b91c1c', accentGreen: '#15803d' },
};

/** Max hue drift permitted while re-lighting an accent. Observed worst case is 2.3°. */
const MAX_SIGNAL_HUE_DRIFT = 5;

/**
 * Minimum OKLCh chroma for a colour that carries meaning. A red washed out toward
 * grey keeps its hue angle, so the hue guard alone passes it, and washing out is
 * the cheapest way to clear a contrast floor.
 *
 * 0.05 is below every signal accent in use and well above a washed-out one. It fits
 * the signal tier only; see {@link MIN_CHROMA_RETENTION} for the brand accents.
 */
const MIN_SIGNAL_CHROMA = 0.05;

const SIGNAL_TOKENS = ['accentRed', 'accentGreen'] as const;

const signalCases = themes.flatMap((theme) =>
  SIGNAL_TOKENS.map((token) => ({
    theme: theme.id,
    token,
    actual: theme[token],
    baseline: SIGNAL_HUE_BASELINE[theme.id][token],
  })),
);

describe('signal accents keep their meaning', () => {
  it.each(signalCases)('$theme: $token stays saturated enough to read as a signal', ({ actual }) => {
    expect(oklchChroma(actual)).toBeGreaterThanOrEqual(MIN_SIGNAL_CHROMA);
  });

  it.each(themes.map((theme) => ({ theme: theme.id, value: theme })))(
    '$theme: danger and success accents never converge',
    ({ value }) => {
      // A red and a green that read alike is a colour-blindness trap on top of a
      // semantic one. 30° is the point at which two OKLCh hues stop being separable.
      expect(hueDistance(oklchHue(value.accentRed), oklchHue(value.accentGreen))).toBeGreaterThan(
        30,
      );
    },
  );
});

/**
 * Brand accents keep their hue too: sliding a colour toward a lighter neighbour is a
 * cheap way to pass a contrast floor, and a contrast assertion does not see it.
 *
 * Baselines are each palette's original hex, under the same rule as
 * SIGNAL_HUE_BASELINE, and share its drift bound (`MAX_SIGNAL_HUE_DRIFT`). Red and
 * green are absent because the signal table already pins them.
 */
const BRAND_HUE_BASELINE: Record<
  string,
  { accentBlue: string; accentCyan: string; accentPurple: string; accentGold: string; accentOrange: string }
> = {
  'tokyo-night': { accentBlue: '#7aa2f7', accentCyan: '#7dcfff', accentPurple: '#bb9af7', accentGold: '#e0af68', accentOrange: '#ff9e64' },
  'neon-arcana': { accentBlue: '#4d7dff', accentCyan: '#00e5ff', accentPurple: '#c873ff', accentGold: '#ffc233', accentOrange: '#ff8a3d' },
  'ember-obsidian': { accentBlue: '#6bb6ff', accentCyan: '#3fd6e0', accentPurple: '#a568ff', accentGold: '#ffc233', accentOrange: '#ff7a1a' },
  synthwave: { accentBlue: '#7b9dff', accentCyan: '#36f9f6', accentPurple: '#ff7edb', accentGold: '#fede5d', accentOrange: '#ff8b39' },
  'rose-pine': { accentBlue: '#9ccfd8', accentCyan: '#9ccfd8', accentPurple: '#c4a7e7', accentGold: '#f6c177', accentOrange: '#ebbcba' },
  arcanum: { accentBlue: '#6b7ff2', accentCyan: '#8fb8c4', accentPurple: '#9b6dff', accentGold: '#d4a843', accentOrange: '#cc7832' },
  'obligatory-light': { accentBlue: '#2855cc', accentCyan: '#0e7490', accentPurple: '#6d28d9', accentGold: '#a16207', accentOrange: '#c2410c' },
};

const BRAND_HUE_TOKENS = [
  'accentBlue', 'accentCyan', 'accentPurple', 'accentGold', 'accentOrange',
] as const satisfies readonly (keyof ArcanumTheme)[];

/**
 * Minimum fraction of its original chroma an accent may retain.
 *
 * {@link MIN_SIGNAL_CHROMA} is absolute and cannot serve the brand tier: some of
 * those accents are pale by design, `arcanum` cyan at 0.047 for one. Measured
 * against its own baseline, a pale accent passes and one washed toward grey fails.
 *
 * 0.5 is just under the most that an honest lift has cost (57.8% retained) and three
 * times what a washed-out colour keeps. Losing more should make somebody look.
 */
const MIN_CHROMA_RETENTION = 0.5;

/**
 * The single registry both accent guards read from. It keeps the token list and its
 * baseline table together, so that a token cannot be hue-pinned without also being
 * chroma-pinned.
 */
const ACCENT_GUARD_TIERS = [
  { tier: 'signal', tokens: SIGNAL_TOKENS, baselines: SIGNAL_HUE_BASELINE },
  { tier: 'brand', tokens: BRAND_HUE_TOKENS, baselines: BRAND_HUE_BASELINE },
] as const satisfies readonly {
  tier: string;
  tokens: readonly (keyof ArcanumTheme)[];
  baselines: Record<string, Partial<Record<keyof ArcanumTheme, string>>>;
}[];

const accentGuardCases = ACCENT_GUARD_TIERS.flatMap(({ tier, tokens, baselines }) => {
  // `as const satisfies` keeps each tier's baseline table at its literal type, so
  // the destructured union can't be indexed by the union of both tiers' tokens —
  // even though each tier only ever indexes its own. Widen to the satisfied shape.
  const table: Record<string, Partial<Record<keyof ArcanumTheme, string>>> = baselines;
  return themes.flatMap((theme) =>
    tokens.map((token) => ({
      tier,
      theme: theme.id,
      token,
      actual: theme[token] as string,
      baseline: table[theme.id][token] as string,
    })),
  );
});

/**
 * Every accent token this file pins a hue baseline for, read out of its own source.
 *
 * It catches a tier declared outside the registry above: the keys of any
 * `*_HUE_BASELINE` Record in this file must all be covered by the chroma guard. A
 * hue guard that does not use a table of that name is not seen.
 */
const THIS_TEST_PATH = 'src/app/lib/themes.contrast.test.ts';

function deriveHuePinnedTokens(): Set<string> {
  const src = stripComments(readFileSync(resolve(process.cwd(), THIS_TEST_PATH), 'utf8'));
  const accentSlots = new Set<string>(ACCENT_TOKENS);
  const found = new Set<string>();
  for (const table of src.matchAll(/const \w*HUE_BASELINE\b[\s\S]*?\n\};/g)) {
    for (const key of table[0].matchAll(/\b(accent[A-Z]\w*)\s*:/g)) {
      if (accentSlots.has(key[1])) found.add(key[1]);
    }
  }
  return found;
}

describe('accents keep their colourfulness', () => {
  it('chroma-guards every token that any hue baseline pins', () => {
    const huePinned = [...deriveHuePinnedTokens()].sort();
    const chromaGuarded = [...new Set(accentGuardCases.map((c) => c.token))].sort();
    // Derived from source on the left, from the registry on the right — so this compares
    // two independently-produced sets and can actually fail, rather than restating one of
    // them. A new hue-guarded tier with no chroma coverage shows up as a left-only token.
    expect(chromaGuarded).toEqual(huePinned);
  });

  it('pins a baseline for every theme in every tier', () => {
    for (const { baselines } of ACCENT_GUARD_TIERS) {
      expect(Object.keys(baselines).sort()).toEqual(themes.map((t) => t.id).sort());
    }
  });

  it.each(accentGuardCases)('$theme: $token stays on its original hue', ({ actual, baseline }) => {
    expect(hueDistance(oklchHue(actual), oklchHue(baseline))).toBeLessThanOrEqual(
      MAX_SIGNAL_HUE_DRIFT,
    );
  });

  it.each(accentGuardCases)(
    '$theme: $token is not washed out toward grey',
    ({ actual, baseline }) => {
      // Hue-pinning alone cannot see this: desaturating in OKLab leaves the hue angle
      // mathematically unchanged, so a fully washed-out accent passes the hue guard in
      // every theme. Chroma is the only channel that registers the loss.
      expect(oklchChroma(actual)).toBeGreaterThanOrEqual(
        MIN_CHROMA_RETENTION * oklchChroma(baseline),
      );
    },
  );
});
