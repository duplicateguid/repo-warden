import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { collectSources, jsxElementAt, rendersWords, stripComments } from './jsxScan';
import { THEMES, type ArcanumTheme } from './themes';
import {
  contrastRatio,
  hueDistance,
  oklchChroma,
  oklchHue,
  perceptualLightness,
} from './contrast';

/**
 * Contrast regression guard.
 *
 * PRODUCT.md sets a hard accessibility floor — body text ≥4.5:1 against its
 * actual surface, large text and non-text indicators ≥3:1 — across seven themes
 * plus a light mode. A single hex nudged in `themes.ts` used to be enough to
 * drop a whole surface below that floor without anything failing; compact row
 * labels shipped at 2.35:1 for exactly that reason.
 * These tables turn the floor into a build-time assertion.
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
 * MIN_TIER_GAP on purpose: it pins the subtlest hover step the palettes already
 * shipped (Nord, since removed, 0.037) rather than inventing a stricter number the design would
 * have to be redrawn to meet. Its job is to stop `bgHover` being flattened into
 * `bgSurface` to dodge a contrast failure.
 */
const MIN_HOVER_STEP = 0.03;

/**
 * Every surface that text can land on — including `bgHover`.
 *
 * `bgHover` belongs here even though it is a *state* surface, and leaving it out
 * was a real bug. The tempting assumption is that a hovered row swaps its ink to
 * `textPrimary`, so the dimmer tiers never meet the hover surface. That is only
 * true of the ink the hover rule actually names. A row like
 *
 *   <button class="hover:bg-[bgHover] hover:text-[textPrimary]">
 *     <span class="text-[textMuted]">STATUS</span>
 *
 * declares muted explicitly on the child, and an explicit declaration always beats
 * an inherited one — so the label stays muted while the background lightens
 * underneath it. The floor held at rest and broke on interaction, which is worse
 * than a uniform failure because it is invisible in a static screenshot.
 *
 * Asserting every tier against every surface is the only version of this test that
 * cannot be defeated by a component's cascade.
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
      // Regression guard for compact row metadata: labels declare textMuted on
      // the span itself, so they keep it while the row's hover background
      // lightens. Hovering must not make metadata harder to read than at rest.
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
 * Accents used as foreground *text* carry the 4.5:1 body-text floor, not just 3:1.
 *
 * This is a *separate* matrix from the 3:1 one above, and the two floors are meant
 * to coexist — do not "simplify" them into one. They guard different uses of the
 * same tokens:
 *   - The 3:1 matrix above covers accents as dots, borders and glyphs, on all four
 *     surfaces INCLUDING bgHover.
 *   - This 4.5 matrix covers accents as *text*, on the three surfaces text is laid
 *     on: bgDeep, bgAlt, bgSurface.
 *
 * Accent text appears in button labels, error copy, status labels, and rendered
 * prose. WCAG AA small text needs 4.5:1, so the non-text floor is not enough.
 *
 * Why the two floors cannot collapse into one:
 *   - A single 3:1 floor would let link and label text ship as low as ~3.5:1 — the
 *     exact class of bug this file exists to stop.
 *   - A single 4.5 floor applied to bgHover as well would fail 28 accent×surface
 *     pairings that only ever render as non-text on that hover surface; clearing
 *     them would mean desaturating the accents until each palette lost its identity.
 * bgHover is therefore excluded from THIS floor by design, not by oversight: accent
 * *text* sits on the static content surfaces, while the row-hover state is a
 * non-text highlight already held to 3:1 by the matrix above.
 *
 * The set of accents-used-as-text is DERIVED from source, never hand-listed. A
 * hand-maintained array drifts silently the moment someone writes
 * `text-[var(--arc-accent-teal)]`, and nothing in this repo typechecks in CI
 * (`build` is `vite build`, which strips types with esbuild; there is no `tsc` step
 * in Taskfile.yml or any workflow), so a `satisfies` clause would buy nothing at
 * merge time — a stale guard would look green while being wrong. Instead the set is
 * built at runtime by scanning the component sources for the two ways an accent
 * becomes foreground text:
 *   - `text-[var(--arc-accent-NAME)]`   — the Tailwind arbitrary text-colour utility
 *   - `color: 'var(--arc-accent-NAME)'` — an inline style colour
 * `backgroundColor`, `border-*` and `bg-*` are deliberately NOT matched: those are
 * non-text uses already covered by the 3:1 matrix above.
 *
 * As of this change the scan finds blue, cyan, purple, green, gold, red and orange.
 * teal and bright have zero text usages anywhere in the app and correctly stay at the
 * 3:1 floor. Orange is the trap: its only text use — the "Prune stale" worktree button
 * in RepoDetailContent.tsx (11px label). `themes.ts` is app-wide, so the token's
 * blast radius is app-wide too; this walk covers all of
 * src/app + packages, and the derived set is asserted non-empty and a superset of the
 * lifted accents so a regex that silently matches nothing can't pass by asserting zero.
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
 * Accents still used as text somewhere in the app.
 *
 * `accentOrange` was removed from this list because its last text usage was *fixed* —
 * the "Prune stale" button in `RepoDetailContent.tsx` painted orange on its own
 * `/15` hover tint and failed 9 of 24 theme/surface pairs, worst 3.63:1 — not because
 * coverage was relaxed. Keeping it here would have meant the cheapest way to make this
 * file green was to leave that button broken, and a guard that punishes fixing a defect
 * eventually gets obeyed.
 *
 * That is the third time a guard in this file has been right about measurement and wrong
 * about scope, so this list is deliberately no longer the only thing standing between
 * the derivation and a silent narrowing: the two tests below check the *mechanism* —
 * that every root still yields files and that the scan reaches repository components.
 * A frozen token list cannot tell "the scan broke" apart from "a usage was
 * legitimately removed"; those tests can.
 */
const EXPECTED_TEXT_ACCENTS = [
  'accentBlue', 'accentCyan', 'accentPurple', 'accentGreen', 'accentGold', 'accentRed',
] as const satisfies readonly (keyof ArcanumTheme)[];

/**
 * Surfaces accent-coloured *text* is laid on.
 *
 * `bgHover` used to be excluded here by hand, with a comment admitting the exclusion
 * was "unverified against every real hover call site". It was wrong: four word-bearing
 * sites did declare accent text inside a hovered container,
 * measured 3.47–4.12:1, and the exclusion was the only reason the guard stayed green.
 *
 * A blanket inclusion is not the fix either, and the measurement says why: *no* accent
 * clears 4.5:1 on `bgHover` in all seven themes — not one of the nine, best case gold at
 * 4.44 — so asserting all four surfaces for every text accent would demand a palette
 * change that has nowhere to go (the accents are already pinned at the floor). The
 * honest rule is therefore conditional, and the condition is derived from source rather
 * than declared here: a token owes 4.5:1 on `bgHover` exactly when some element actually
 * paints words in it inside a hovered container. Today nothing does, so the derived set
 * is empty and this asserts what it always did — but if a site reappears, the token
 * gains the surface and the case fires with the real number instead of being excluded.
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
    // The original bug this guards was a scan whose scope silently excluded the one
    // file that mattered. A root that resolves to zero files — moved directory, changed
    // extension filter — makes every assertion below pass by covering nothing.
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
 * Now that the text ramp is asserted against `bgHover`, the cheap way to make a
 * future failure go green is to slide `bgHover` toward `bgSurface` until the
 * contrast problem disappears. That trades a legibility bug for an affordance
 * bug: a hover state nobody can see. Pin the affordance so both stay honest.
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
  // Vitest runs with the package root as cwd (see vite.config.ts `root`).
  const themeCss = readFileSync(resolve(process.cwd(), 'src/styles/theme.css'), 'utf8');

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
 * Signal accents must keep their hue.
 *
 * Six accents were lightened to clear the 3:1 non-text floor on `bgHover`. They were
 * scaled in linear light, which moves lightness (and, near the gamut edge, chroma)
 * without moving hue — but nothing structurally prevented that, and a red that
 * drifts toward orange weakens the error signal it exists to carry.
 *
 * The baseline below is each palette's *original upstream* colour, kept as a hex
 * rather than a bare angle so it stays legible and traceable. The assertion allows
 * luminance work and forbids hue work: bump these only when the palette's identity
 * genuinely changes, never to make a contrast failure go away.
 *
 * `rose-pine`'s "green" slot is a pine teal at ~228°, not a green. That is the
 * palette's identity, which is precisely why this test pins per-theme baselines
 * instead of asserting a universal "green must be green" band.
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
 * Minimum OKLCh chroma for a colour that carries meaning.
 *
 * Hue drift is only half the way to kill a signal accent, and the less likely half.
 * Desaturating a red toward grey collapses chroma from ~0.16 to ~0.02 while leaving
 * the hue angle where it was — scaling the OKLab a/b axes by a common factor leaves
 * `atan2(b, a)` mathematically unchanged — so a hue-only guard stays green on a
 * colour nobody would call red, in *every* theme rather than merely some of them.
 * That matters because desaturation is not a hypothetical edit: it is what happens
 * when an accent is pushed for luminance against a pinned channel, and it is the
 * cheapest way to make a future contrast failure go away.
 *
 * 0.05 sits below every shipped signal accent (the floor was the since-removed nord's green at
 * 0.075) and well above where a washed-out one lands (0.006-0.029).
 *
 * This absolute floor fits the signal tier only; see {@link MIN_CHROMA_RETENTION}
 * for why the brand accents need a relative guard instead.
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
 * Brand accents keep their hue too.
 *
 * `SIGNAL_HUE_BASELINE` pins red and green because they carry *meaning* — a red that
 * drifts toward orange weakens the error signal — and that is the right priority. But
 * this change moved four more accents that render as text (blue, cyan, purple, gold)
 * plus orange, and those carry brand identity. The hole this closes is the same one a
 * ratio-only guard leaves open: the cheapest way to pass a future contrast failure is
 * to slide a colour toward a lighter neighbouring hue, and a contrast assertion will
 * happily wave that through. Every text accent that was (or could be) lifted therefore
 * needs a hue anchor, not just the two signal ones. The since-removed dracula's purple moved 3.05° to
 * reach the text floor here — inside tolerance, but only because it is measured.
 *
 * Baselines are each palette's pre-lift hex — same convention as SIGNAL_HUE_BASELINE:
 * legible, traceable, bumped only on a genuine identity change, never to dodge a
 * contrast failure. red/green are intentionally absent — they are already pinned, more
 * strictly, by the signal table above; duplicating them here would let the two drift
 * apart. The drift bound is shared (`MAX_SIGNAL_HUE_DRIFT`, 5°).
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
 * {@link MIN_SIGNAL_CHROMA} is an *absolute* floor, and it only fits the signal tier:
 * red and green have to be colourful in their own right to read as pass/fail. The brand
 * tier cannot take an absolute floor at all, because two shipped accents are legitimately
 * below it — the since-removed `gruvbox-dark` blue at 0.043 and `arcanum` cyan at 0.047 are palette identity,
 * not defects. Picking a lower constant to accommodate them would set it at ~0.04, which is
 * inside the band a desaturation attack lands in (0.006-0.029), so it would guard nothing.
 *
 * Measuring each token against *its own* frozen baseline sidesteps the choice. A low-chroma
 * palette colour is compared to the low-chroma value it shipped as, so it passes at 100%
 * retention, while any token washed toward grey fails regardless of where it started.
 *
 * 0.5 comes from the measured distribution, not from taste:
 *   - worst *legitimate* retention is 57.8% (the since-removed `dracula` accentRed, whose lift is pinned at
 *     R=255 so the luminance gain has to come out of chroma — disclosed when it landed)
 *   - the strongest desaturation attack, scaling the OKLab a/b axes so hue is mathematically
 *     invariant, tops out at 16.7% retention across all token-instances measured at the time (56, across the eight themes then shipped)
 * so the floor sits 3.3x above the attack and just under the worst honest value. That last
 * margin is deliberately tight: losing more than half of an accent's colourfulness should
 * require a human to look at it and re-freeze the baseline on purpose.
 */
const MIN_CHROMA_RETENTION = 0.5;

/**
 * The single registry both accent guards read from.
 *
 * Keeping the token list and its baseline table together, and having the hue and chroma
 * guards iterate this rather than their own arrays, means a token cannot be hue-pinned
 * without also being chroma-pinned. That relationship is now structural — there is no
 * assertion to skip, because there is no way to express the gap.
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
 * Every accent token this file pins a hue baseline for, read out of the file's own source.
 *
 * The registry above makes the within-tier gap unrepresentable, but it cannot stop someone
 * declaring a *third* tier with its own baseline table and its own hue `describe`, bypassing
 * the registry entirely — which is the realistic shape of this mistake, and one that an
 * assertion counting the registry against itself would never see.
 *
 * So the expected set is derived from the source rather than authored: any `*_HUE_BASELINE`
 * Record anywhere in this file contributes its token keys, and all of them must be covered
 * by the chroma guard. Adding a hue-guarded tier without a chroma counterpart fails here.
 *
 * Known limit, stated rather than papered over: this finds tokens via `*_HUE_BASELINE`
 * declarations. A hue guard written against inline literals instead of a baseline table
 * would not be seen. That naming convention is the contract.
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
