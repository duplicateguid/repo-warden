/**
 * Greyscale state-contrast harness.
 *
 * WCAG contrast ratio is derived from relative luminance and ignores hue
 * entirely. So `contrastRatio(a, b) < 3` between the two channels that carry a
 * state distinction *is* the formal statement "these two states are separable
 * by hue alone" — which is what breaks for a greyscale display, a monochrome
 * printout, and the ~8% of men with a colour vision deficiency.
 *
 * That makes the check a pure computation over `THEMES`: no rendering, no
 * screenshots, no browser. It runs in milliseconds and it resolves the *real*
 * per-theme `--arc-*` values, which is the part that makes it find things.
 *
 * ─────────────────────────────────────────────────────────────────────────────
 * A PASS HERE IS NOT A PROOF OF ACCESSIBILITY.
 *
 * This measures one comparison you named. It cannot see whether a state is
 * carried by a glyph, a border thickness, an outline that is simply absent when
 * resting, a written label, or a position — and in practice most states are
 * carried that way, correctly, while measuring far below 3:1 on their fill.
 * Colour maths has no access to that judgement; it stays with the author.
 *
 * Two rules follow, and both are load-bearing:
 *
 * 1. NAME THE PAIR. This deliberately will not infer what to compare against
 *    what. Inference is how a real defect gets a confident pass: comparing an
 *    edge with its resting edge can look fine when the comparison that matters
 *    is edge-vs-its-own-fill. An API that guessed would have cleared them.
 *
 * 2. NEVER WRITE AN ASSERTION YOU EXPECT TO FAIL. If a surface separates
 *    structurally, assert the structural channel — an outline against the fill
 *    it sits on — not the chromatic one. Asserting fill-vs-fill on two states
 *    that were never meant to differ in fill produces a red test on correct
 *    code, and a red test reads as an instruction to change the code. That is
 *    how someone ends up cranking the disposition-pill tint past the point
 *    where the label contrast that `disposition.ts` documents quietly breaks.
 *    If the assertion is red and the code is right, the assertion was wrong.
 *
 * 3. THE DURABLE FIX IS A TOKEN THAT CANNOT COLLIDE, NOT A MEASUREMENT THAT
 *    HAPPENS TO CLEAR. `theme.css` sets `--ring: var(--arc-text-primary)` and
 *    records why: "cyan-on-cyan is why the ring used to disappear on Dracula and
 *    Rosé Pine." Choosing ink — the one token guaranteed to clear every surface
 *    in every theme — removed the whole class of bug at the root, where tuning
 *    an accent per theme would have had to be re-verified on every retune. Where
 *    you can, prefer a structural or token-level choice that cannot fail over a
 *    number that currently passes. This file measures; it does not design.
 * ─────────────────────────────────────────────────────────────────────────────
 */

import { contrastRatio, formatHexColor, mixOklab, parseHexColor } from './contrast';
import { CSS_VAR_MAP, THEMES, type ArcanumTheme } from '../app/lib/themes';

/** WCAG 1.4.11 floor for non-text UI state and boundaries. */
export const NON_TEXT_MIN = 3;

/** WCAG 1.4.3 floor for body text. */
export const TEXT_MIN = 4.5;

/** A `--arc-*` custom property name, e.g. `'--arc-accent-purple'`. */
export type ArcToken = `--${string}`;

/**
 * A colour to measure.
 *
 * `mix` mirrors CSS `color-mix(in oklab, <with> <percent>%, <base>)` — two opaque
 * colours blended in oklab. `alpha` mirrors Tailwind's `bg-[var(--x)]/<percent>`,
 * which compiles to `color-mix(in oklab, var(--x) <percent>%, transparent)`: the
 * token carries an *alpha channel* and the painter composites it onto the backdrop
 * in sRGB. The two are different operations and do not agree — modelling an alpha
 * wash as a `mix` overstates the result by up to ~5%, and it overstates it
 * *optimistically*, which is the wrong direction for a floor.
 *
 * Pick the one the component actually emits. `color-mix(in_oklab,...)` in a class
 * name is `mix`; a `/NN` suffix is `alpha`.
 *
 * `base`/`over` are required and have no default *on purpose*. An element painted
 * with a translucent or mixed fill composites onto whatever is actually behind it,
 * and assuming the wrong backdrop yields a confidently wrong number. Being forced
 * to name the surface is the moment you notice you don't know what it is — which is
 * how the board's drop target was found mixing against a hard-coded
 * `--arc-bg-deep` while sitting on a transparent column body.
 */
export type ColorSpec =
  | { readonly token: ArcToken }
  | {
      readonly mix: {
        readonly base: ArcToken;
        readonly with: ArcToken;
        readonly percent: number;
      };
    }
  | {
      readonly alpha: {
        readonly over: ArcToken;
        readonly with: ArcToken;
        readonly percent: number;
      };
    };

export interface ThemeMeasurement {
  readonly theme: string;
  readonly ratio: number;
  readonly a: string;
  readonly b: string;
  readonly passes: boolean;
}

export interface StateContrastSpec {
  /**
   * What distinction this pair carries, phrased so the failure message reads as
   * a sentence — e.g. `'a selected board card from a resting one'`.
   */
  readonly what: string;
  readonly a: ColorSpec;
  readonly b: ColorSpec;
  /** Defaults to {@link NON_TEXT_MIN}. Pass {@link TEXT_MIN} for text. */
  readonly min?: number;
}

const TOKEN_KEYS: ReadonlyMap<string, keyof ArcanumTheme> = new Map(CSS_VAR_MAP);

/** Resolve a `--arc-*` name to its literal hex value in one theme. */
export function resolveToken(theme: ArcanumTheme, token: ArcToken): string {
  const key = TOKEN_KEYS.get(token);
  if (key === undefined) {
    throw new Error(
      `Unknown theme token ${token}. Known tokens: ${[...TOKEN_KEYS.keys()].join(', ')}`,
    );
  }
  return theme[key] as string;
}

/**
 * Composite `src` at `alpha` (0-1) over an opaque `backdrop`, per-channel in sRGB.
 *
 * This is source-over in the device space, which is what the painter does for a
 * translucent `background-color`. It is deliberately *not* an oklab interpolation:
 * `mixOklab` converts to a perceptual space and back, and the round trip is what
 * makes the two models disagree.
 */
function compositeOver(src: string, backdrop: string, alpha: number): string {
  const [sr, sg, sb] = parseHexColor(src);
  const [dr, dg, db] = parseHexColor(backdrop);
  const blend = (s: number, d: number): number => s * alpha + d * (1 - alpha);
  return formatHexColor([blend(sr, dr), blend(sg, dg), blend(sb, db)]);
}

/** Resolve a {@link ColorSpec} to a literal hex value in one theme. */
export function resolveColor(theme: ArcanumTheme, spec: ColorSpec): string {
  if ('token' in spec) return resolveToken(theme, spec.token);
  if ('alpha' in spec) {
    const { over, with: withToken, percent } = spec.alpha;
    return compositeOver(
      resolveToken(theme, withToken),
      resolveToken(theme, over),
      percent / 100,
    );
  }
  const { base, with: withToken, percent } = spec.mix;
  return mixOklab(resolveToken(theme, base), resolveToken(theme, withToken), percent);
}

const ALPHA_FILL = /(?:^|\s)bg-\[var\((--arc-[a-z-]+)\)\]\/(\d+)/g;
const MIX_FILL =
  /(?:^|\s)bg-\[color-mix\(in_oklab,var\((--arc-[a-z-]+)\)_(\d+)%,var\((--arc-[a-z-]+)\)\)\]/g;

/**
 * Derive the {@link ColorSpec} for a fill from the class string the component
 * actually emits.
 *
 * Prefer this over hand-writing `mix` or `alpha` whenever the constant is
 * reachable. Both idioms are in deliberate use — an opaque `color-mix` where a
 * floor must hold, an alpha wash where the fill only reinforces — so neither can
 * be removed, and a hand-written spec is a second, independent statement of which
 * one a component uses. When the component switches idiom, that statement goes
 * stale silently: both models return a plausible colour, and the mismatch reads
 * as a small optimistic bias rather than an error. Deriving it means the pin
 * cannot disagree with the component.
 *
 * Both patterns require a token boundary, so a variant fill (`hover:bg-[…]`,
 * `dark:bg-[…]`) is not a resting fill and never matches. Without that anchor the
 * first *recognised* fill in the string wins regardless of variant, which returns
 * a hover colour as the resting one — the same silent wrong-fill selection this
 * helper exists to prevent, moved from the pin's author into the parser.
 *
 * @throws TypeError when no fill is recognised, so a renamed utility fails the
 * suite rather than quietly measuring the wrong thing, and when more than one
 * resting fill is present, since choosing between them would be a guess.
 *
 * The second throw counts occurrences, not distinct fills, so a class string
 * carrying the *same* resting fill twice — a duplicate from a `clsx` merge —
 * throws despite being unambiguous. That false positive is deliberate:
 * de-duplicating first means deciding when two fills are "the same", which is a
 * guess from the same family as the one this helper removes. A spurious throw is
 * loud, immediate, and cleared by deleting the duplicate class.
 */
/**
 * A capture from `MIX_FILL` or `ALPHA_FILL`, both of which match a leading
 * `--`, so the narrowing is true by construction of the pattern that produced
 * it. TypeScript cannot see that through `RegExpMatchArray`.
 */
function asToken(captured: string): ArcToken {
  return captured as ArcToken;
}

export function fillSpec(className: string, over: ArcToken): ColorSpec {
  const mixes = [...className.matchAll(MIX_FILL)];
  const alphas = [...className.matchAll(ALPHA_FILL)];
  const total = mixes.length + alphas.length;
  if (total > 1) {
    throw new TypeError(`ambiguous background fill (${total} found) in: ${className}`);
  }
  const [mix] = mixes;
  if (mix) {
    return { mix: { base: asToken(mix[3]), with: asToken(mix[1]), percent: Number(mix[2]) } };
  }
  const [alpha] = alphas;
  if (alpha) {
    return { alpha: { over, with: asToken(alpha[1]), percent: Number(alpha[2]) } };
  }
  throw new TypeError(`no recognised background fill in: ${className}`);
}

function describeColor(spec: ColorSpec): string {
  if ('token' in spec) return spec.token;
  if ('alpha' in spec) {
    return `${spec.alpha.with} at ${spec.alpha.percent}% alpha over ${spec.alpha.over}`;
  }
  return `color-mix(in oklab, ${spec.mix.with} ${spec.mix.percent}%, ${spec.mix.base})`;
}

/**
 * Measure one named pair across every theme. Returns rather than asserts, for
 * reporting and for tests that want to inspect the distribution.
 */
export function measureAcrossThemes(spec: StateContrastSpec): ThemeMeasurement[] {
  const min = spec.min ?? NON_TEXT_MIN;
  return Object.entries(THEMES).map(([id, theme]) => {
    const a = resolveColor(theme, spec.a);
    const b = resolveColor(theme, spec.b);
    const ratio = Number(contrastRatio(a, b).toFixed(2));
    return { theme: id, ratio, a, b, passes: ratio >= min };
  });
}

function formatFailure(spec: StateContrastSpec, rows: readonly ThemeMeasurement[]): string {
  const min = spec.min ?? NON_TEXT_MIN;
  const failed = rows.filter((row) => !row.passes);
  const body = rows
    .map((row) => `  ${row.theme.padEnd(18)} ${row.ratio.toFixed(2).padStart(6)}  ${row.a} vs ${row.b}${row.passes ? '' : '   <-- FAIL'}`)
    .join('\n');
  return [
    `Hue-only state: nothing distinguishes ${spec.what} without colour.`,
    '',
    `  ${describeColor(spec.a)}`,
    `  ${describeColor(spec.b)}`,
    '',
    `${failed.length} of ${rows.length} themes fall under ${min}:1.`,
    body,
    '',
    'If these two states are meant to differ by more than fill, assert the channel',
    'that actually carries the distinction instead — an outline against the fill it',
    'sits on, or a thickness change. If they are not, the states need a second',
    'channel: thickness, silhouette, glyph, position or text.',
  ].join('\n');
}

/**
 * Assert a named pair stays distinguishable in all 7 themes with hue removed.
 *
 * @example
 * expectSeparableInAllThemes({
 *   what: 'a selected board card from a resting one',
 *   a: { token: '--arc-accent-purple' },
 *   b: { token: '--arc-border' },
 * });
 */
export function expectSeparableInAllThemes(spec: StateContrastSpec): ThemeMeasurement[] {
  const rows = measureAcrossThemes(spec);
  if (rows.some((row) => !row.passes)) {
    throw new Error(formatFailure(spec, rows));
  }
  return rows;
}
