/**
 * Greyscale state-contrast harness.
 *
 * The WCAG contrast ratio ignores hue, so `contrastRatio(a, b) < 3` between the two
 * colours that carry a state means that the states differ by hue alone. That is lost
 * on a greyscale display and to a colour vision deficiency. This computes it from
 * `THEMES`, without a browser.
 *
 * A pass is not a proof of accessibility: it measures the one pair you named and
 * cannot see a glyph, a border, a label or a position. Two rules follow:
 *
 * 1. Name the pair. The harness does not guess what to compare with what.
 * 2. Assert the channel that carries the state, for instance an outline against the
 *    fill it sits on. Do not assert two fills that were never meant to differ: the
 *    test fails on correct code and invites changing it.
 *
 * Where you can, use a token that cannot collide, as `--ring` does in `theme.css`,
 * rather than a pair that happens to pass.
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
 * A colour to measure. Pick the form that the component emits:
 *
 * - `mix` is CSS `color-mix(in oklab, <with> <percent>%, <base>)`, two opaque
 *   colours blended in oklab.
 * - `alpha` is Tailwind's `bg-[var(--x)]/<percent>`, a translucent colour that the
 *   painter composites onto the backdrop in sRGB.
 *
 * They do not agree: modelling an alpha wash as a `mix` overstates the result by up
 * to ~5%. `base` and `over` have no default, because the wrong backdrop gives a
 * wrong number without a sign of it.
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
 * Derive the {@link ColorSpec} for a fill from the class string the component emits.
 * Prefer this over writing `mix` or `alpha` by hand, which goes stale without a sign
 * when the component switches from one to the other.
 *
 * A variant fill (`hover:bg-[…]`, `dark:bg-[…]`) is not a resting fill and never
 * matches.
 *
 * @throws TypeError when no fill is recognised, so that a renamed utility fails the
 * suite, and when more than one resting fill is present, since choosing would be a
 * guess. The same fill twice also throws; delete the duplicate class.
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
