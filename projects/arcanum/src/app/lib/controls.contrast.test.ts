// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve as resolvePath } from 'node:path';
import { collectSources, jsxElementAt, rendersWords, stripComments } from '../../testing/jsxScan';
import { THEMES, type ArcanumTheme } from './themes';
import { contrastRatio, mixOklab, perceptualLightness } from '../../testing/contrast';
import {
  ACCENT_FILL_HOVER_PERCENT,
  ACCENT_FILL_PERCENT,
  ACCENT_TOKEN,
  ACTION_INK,
  ACTION_SKIN,
  BADGE_SKIN,
  type AccentName,
} from './controls';

/**
 * Contrast guard for the accent-tinted action and badge vocabulary.
 *
 * `themes.contrast.test.ts` asserts the accent tokens at the **3:1 non-text**
 * floor, which is correct for what accents were designed to be: status dots,
 * borders and glyphs. That matrix is passing and stays as it is. It simply does
 * not cover an accent used as *foreground text*, where the floor is 4.5:1 — and
 * Controls previously did exactly that, painting a label in the same accent
 * that tinted its own background. Purple ink on a purple `/30` hover tint
 * measured 2.15:1 at worst.
 *
 * `disposition.contrast.test.ts` is the precedent for the shape below; this is
 * the same guard generalised to the shared vocabulary in `controls.ts`, with one
 * addition it did not need: a **hover** state. Hover was the worst state in the
 * original defect, which is exactly backwards — that is the moment the user is
 * committing to the click — so it is asserted here explicitly rather than left
 * to follow from the resting case.
 *
 * The assertions are deliberately split into a *structural* group (which reads
 * the class strings, and so catches someone reintroducing accent-as-label-ink or
 * an alpha tint) and a *numeric* group (which catches a palette regression).
 * Either alone is defeatable; together they are not. Everything is derived by
 * parsing the exported constants, so this asserts the colour the components
 * actually paint rather than a copy of it.
 */

/** WCAG AA small-text floor — what every one of these labels owes. */
const SMALL_TEXT_FLOOR = 4.5;
/** WCAG AA non-text floor — what the border, a graphical object, owes. */
const NON_TEXT_FLOOR = 3;
/**
 * Minimum OKLab lightness step between the resting and hovered fill. The text
 * ramp already uses 0.04 as the threshold for "two values the eye resolves as
 * different" (see `themes.ts`), so a hover that moves less than that is not a
 * hover state, it is a rounding error.
 */
const HOVER_STEP_FLOOR = 0.04;

/** `text-[var(--arc-foo)]` → `--arc-foo`. */
const INK_PATTERN = /text-\[var\((--arc-[a-z-]+)\)\]/;
/** `border-[var(--arc-foo)]` → `--arc-foo`. */
const BORDER_PATTERN = /border-\[var\((--arc-[a-z-]+)\)\]/;
/** `bg-[color-mix(in_oklab,var(--arc-foo)_10%,var(--arc-bg-surface))]` → parts. */
const FILL_PATTERN = /(?<!hover:)bg-\[color-mix\(in_oklab,var\((--arc-[a-z-]+)\)_(\d+)%,var\((--arc-[a-z-]+)\)\)\]/;
/** The same, but the `hover:` variant. */
const HOVER_FILL_PATTERN = /hover:bg-\[color-mix\(in_oklab,var\((--arc-[a-z-]+)\)_(\d+)%,var\((--arc-[a-z-]+)\)\)\]/;

/** Map a `--arc-*` custom property back to its `ArcanumTheme` field. */
const TOKEN_TO_FIELD: Record<string, keyof ArcanumTheme> = {
  '--arc-bg-deep': 'bgDeep',
  '--arc-bg-alt': 'bgAlt',
  '--arc-bg-surface': 'bgSurface',
  '--arc-bg-hover': 'bgHover',
  '--arc-text-muted': 'textMuted',
  '--arc-text-secondary': 'textSecondary',
  '--arc-text-primary': 'textPrimary',
  '--arc-accent-blue': 'accentBlue',
  '--arc-accent-cyan': 'accentCyan',
  '--arc-accent-purple': 'accentPurple',
  '--arc-accent-green': 'accentGreen',
  '--arc-accent-gold': 'accentGold',
  '--arc-accent-red': 'accentRed',
  '--arc-accent-orange': 'accentOrange',
};

function resolve(theme: ArcanumTheme, token: string): string {
  const field = TOKEN_TO_FIELD[token];
  if (!field) throw new Error(`unmapped theme token: ${token}`);
  return theme[field] as string;
}

function matchOrThrow(pattern: RegExp, source: string, what: string): RegExpExecArray {
  const found = pattern.exec(source);
  if (!found) throw new Error(`${what} not found in: ${source}`);
  return found;
}

/** A fill, computed the same way the browser's `color-mix` paints it. */
function fillFrom(theme: ArcanumTheme, classes: string, pattern: RegExp, what: string): string {
  const [, accentToken, percent, baseToken] = matchOrThrow(pattern, classes, what);
  return mixOklab(resolve(theme, baseToken), resolve(theme, accentToken), Number(percent));
}

const ACCENTS = Object.keys(ACCENT_TOKEN) as AccentName[];
const themes = Object.values(THEMES);
const cases = themes.flatMap((theme) => ACCENTS.map((accent) => ({ theme: theme.id, accent, value: theme })));
const skins = ACCENTS.flatMap((accent) => [
  { accent, kind: 'action' as const, classes: ACTION_SKIN[accent] },
  { accent, kind: 'badge' as const, classes: BADGE_SKIN[accent] },
]);

describe('accent skins keep hue out of the legibility path', () => {
  it.each(skins)('$kind/$accent: the label is painted in ink, never in an accent', ({ classes }) => {
    const [, ink] = matchOrThrow(INK_PATTERN, classes, 'label ink');
    expect(ink).toMatch(/^--arc-text-/);
    expect(ink).not.toMatch(/^--arc-accent-/);
  });

  it.each(skins)(
    '$kind/$accent: the fill is an opaque color-mix, not a backdrop-dependent alpha tint',
    ({ accent, classes }) => {
      const [, accentToken, , baseToken] = matchOrThrow(FILL_PATTERN, classes, 'fill');
      expect(accentToken).toBe(ACCENT_TOKEN[accent]);
      expect(baseToken).toBe('--arc-bg-surface');
      // `bg-[...]/40`-style alpha would put the control's real colour at the
      // mercy of whatever surface it lands on — a dialog is `--arc-bg-deep`, a
      // panel is `--arc-bg-surface` — which is what made the original failure
      // invisible to a single-surface check.
      expect(classes).not.toMatch(/bg-\[[^\]]*\]\/\d/);
    },
  );

  it.each(skins)('$kind/$accent: the declared fill percentage is the exported one', ({ classes }) => {
    const [, , percent] = matchOrThrow(FILL_PATTERN, classes, 'fill');
    expect(Number(percent)).toBe(ACCENT_FILL_PERCENT);
  });

  it.each(ACCENTS.map((accent) => ({ accent })))(
    'action/$accent: the border carries the accent at full strength, so hue still reads',
    ({ accent }) => {
      const [, border] = matchOrThrow(BORDER_PATTERN, ACTION_SKIN[accent], 'border');
      expect(border).toBe(ACCENT_TOKEN[accent]);
      // An alpha border would be as backdrop-dependent as an alpha fill.
      expect(ACTION_SKIN[accent]).not.toMatch(/border-\[[^\]]*\]\/\d/);
    },
  );

  it.each(ACCENTS.map((accent) => ({ accent })))(
    'action/$accent: hover mixes in more accent than rest, and says so',
    ({ accent }) => {
      const [, accentToken, percent, baseToken] = matchOrThrow(
        HOVER_FILL_PATTERN,
        ACTION_SKIN[accent],
        'hover fill',
      );
      expect(accentToken).toBe(ACCENT_TOKEN[accent]);
      expect(baseToken).toBe('--arc-bg-surface');
      expect(Number(percent)).toBe(ACCENT_FILL_HOVER_PERCENT);
      expect(ACCENT_FILL_HOVER_PERCENT).toBeGreaterThan(ACCENT_FILL_PERCENT);
    },
  );

  it.each(ACCENTS.map((accent) => ({ accent })))(
    'badge/$accent: a badge is not a control, so it has no hover state',
    ({ accent }) => {
      expect(BADGE_SKIN[accent]).not.toContain('hover:');
    },
  );
});

describe('accent action labels clear the WCAG AA small-text floor', () => {
  it.each(cases)('$theme/$accent: label ink on the resting fill is at least 4.5:1', ({ value, accent }) => {
    const classes = ACTION_SKIN[accent];
    const [, ink] = matchOrThrow(INK_PATTERN, classes, 'label ink');
    const ratio = contrastRatio(resolve(value, ink), fillFrom(value, classes, FILL_PATTERN, 'fill'));
    expect(ratio).toBeGreaterThanOrEqual(SMALL_TEXT_FLOOR);
  });

  /**
   * The state the original defect was worst in, and the one a resting-state-only
   * check cannot see. Hover mixes *more* accent into the fill, so it always has
   * less headroom than rest — asserting rest alone would let a hover regression
   * through silently.
   */
  it.each(cases)('$theme/$accent: label ink on the hovered fill is at least 4.5:1', ({ value, accent }) => {
    const classes = ACTION_SKIN[accent];
    const [, ink] = matchOrThrow(INK_PATTERN, classes, 'label ink');
    const ratio = contrastRatio(resolve(value, ink), fillFrom(value, classes, HOVER_FILL_PATTERN, 'hover fill'));
    expect(ratio).toBeGreaterThanOrEqual(SMALL_TEXT_FLOOR);
  });
});

describe('accent badge labels clear the WCAG AA small-text floor', () => {
  it.each(cases)('$theme/$accent: label ink on the badge fill is at least 4.5:1', ({ value, accent }) => {
    const classes = BADGE_SKIN[accent];
    const [, ink] = matchOrThrow(INK_PATTERN, classes, 'label ink');
    const ratio = contrastRatio(resolve(value, ink), fillFrom(value, classes, FILL_PATTERN, 'fill'));
    expect(ratio).toBeGreaterThanOrEqual(SMALL_TEXT_FLOOR);
  });
});

describe('accent action borders clear the WCAG AA non-text floor', () => {
  /**
   * Asserted at rest *and* on hover.
   *
   * This started as a rest-only assertion with a written-down excuse: the fill
   * closing on the accent is the hover signal, so the inner edge was allowed to
   * fade (it measured 2.58:1). Lifting the accent tokens to the text floor
   * removed the need for the excuse — the hover fill now separates from
   * its own border at 3.08:1 — so the weaker assertion went with it. If a future
   * palette change costs that back, this should fail loudly rather than quietly
   * reverting to a compromise nobody re-examined.
   */
  const borderCases = cases.flatMap(({ theme, accent, value }) => [
    { theme, accent, value, state: 'rest' as const, pattern: FILL_PATTERN, what: 'fill' },
    { theme, accent, value, state: 'hover' as const, pattern: HOVER_FILL_PATTERN, what: 'hover fill' },
  ]);

  it.each(borderCases)(
    '$theme/$accent: the accent border on its own $state fill is at least 3:1',
    ({ value, accent, pattern, what }) => {
      const classes = ACTION_SKIN[accent];
      const [, border] = matchOrThrow(BORDER_PATTERN, classes, 'border');
      const ratio = contrastRatio(resolve(value, border), fillFrom(value, classes, pattern, what));
      expect(ratio).toBeGreaterThanOrEqual(NON_TEXT_FLOOR);
    },
  );
});

describe('hovering an accent action is visible', () => {
  it.each(cases)('$theme/$accent: the fill moves at least 0.04 in OKLab lightness', ({ value, accent }) => {
    const classes = ACTION_SKIN[accent];
    const rest = fillFrom(value, classes, FILL_PATTERN, 'fill');
    const hover = fillFrom(value, classes, HOVER_FILL_PATTERN, 'hover fill');
    expect(Math.abs(perceptualLightness(hover) - perceptualLightness(rest))).toBeGreaterThanOrEqual(
      HOVER_STEP_FLOOR,
    );
  });
});

describe('an accent action stays a visible shape against the page', () => {
  /**
   * The other edge. The assertions above cover the border against the fill it
   * *encloses*; this covers it against the surface the button *sits on*.
   *
   * This is not decoration. The resting fill is `--arc-bg-surface` with 10%
   * accent mixed in, so against the surfaces a button actually lands on it
   * measures 1.00–1.02:1 — invisible, by design. The border is therefore the
   * only thing that defines the control's shape, which makes its contrast with
   * the page a real usability floor rather than a nicety.
   *
   * It currently passes with room to spare (worst 3.46:1 when measured, the since-removed gruvbox-dark/red on
   * `--arc-bg-hover`) purely because the accent tokens were lifted to the *text*
   * floor — a side effect of somebody else's guard. Side effects are
   * exactly the thing that quietly stops being true, so it is pinned here.
   */
  const BACKDROPS = ['--arc-bg-deep', '--arc-bg-alt', '--arc-bg-surface', '--arc-bg-hover'] as const;
  const backdropCases = cases.flatMap(({ theme, accent, value }) =>
    BACKDROPS.map((backdrop) => ({ theme, accent, value, backdrop })),
  );

  it.each(backdropCases)(
    '$theme/$accent: the border is at least 3:1 against $backdrop behind it',
    ({ value, accent, backdrop }) => {
      const [, border] = matchOrThrow(BORDER_PATTERN, ACTION_SKIN[accent], 'border');
      expect(contrastRatio(resolve(value, border), resolve(value, backdrop))).toBeGreaterThanOrEqual(
        NON_TEXT_FLOOR,
      );
    },
  );
});

/**
 * Where the walls actually are.
 *
 * An earlier version of this probed a fixed delta — "`ACCENT_FILL_PERCENT + 4`
 * must breach the border floor". That passed, and then the accent tokens were
 * lifted and it started failing, because the lift bought twelve points of border
 * headroom and the probe was calibrated to a palette that no longer existed. The
 * assertion had encoded an answer instead of a question.
 *
 * So these *derive* the breach point by searching upward, and assert two things
 * about it: the chosen percentage is below it (it holds), and it is not far above
 * it (the percentage is genuinely constrained, so raising it is not free). When a
 * palette moves, the failure message names the new breach point instead of merely
 * announcing that a magic number stopped being true.
 */
const MAX_PERCENT = 100;

/** First integer percentage at which `breached` becomes true, or -1. */
function firstBreach(breached: (percent: number) => boolean): number {
  for (let percent = 1; percent <= MAX_PERCENT; percent += 1) {
    if (breached(percent)) return percent;
  }
  return -1;
}

/** Worst ratio across every theme and accent at a given mix percentage. */
function worstAt(percent: number, ratio: (theme: ArcanumTheme, accentHex: string, fill: string) => number): number {
  return Math.min(
    ...themes.flatMap((theme) =>
      ACCENTS.map((accent) => {
        const accentHex = resolve(theme, ACCENT_TOKEN[accent]);
        return ratio(theme, accentHex, mixOklab(theme.bgSurface, accentHex, percent));
      }),
    ),
  );
}

describe('the tint percentages sit below a wall that is close enough to matter', () => {
  /**
   * Hover is bounded first by the *border*: the fill closes on the accent it is
   * outlined with. Measured on the shipping palette the wall is at 26% and hover
   * is 24% — two points of margin, which is why hover cannot simply be pushed up
   * to make the control feel more emphatic.
   */
  it('the hover mix is below the border-floor wall, and close to it', () => {
    const wall = firstBreach((percent) => worstAt(percent, (_t, accentHex, fill) => contrastRatio(accentHex, fill)) < NON_TEXT_FLOOR);
    expect(wall).toBeGreaterThan(ACCENT_FILL_HOVER_PERCENT);
    expect(wall).toBeLessThanOrEqual(ACCENT_FILL_HOVER_PERCENT + 6);
  });

  /** The label floor is the outer bound: further away, but still a real wall. */
  it('the hover mix is below the label-floor wall', () => {
    const wall = firstBreach((percent) => worstAt(percent, (theme, _a, fill) => contrastRatio(theme.textPrimary, fill)) < SMALL_TEXT_FLOOR);
    expect(wall).toBeGreaterThan(ACCENT_FILL_HOVER_PERCENT);
    expect(wall).toBeLessThanOrEqual(ACCENT_FILL_HOVER_PERCENT + 12);
  });

  /**
   * The resting mix is *not* bounded by a contrast floor — at 10% the border sits
   * at 3.84:1, with the wall 16 points away. It is bounded by the hover step: rest
   * has to stay far enough below the hover fill for the two to read as different
   * states. That wall is at 14%, so the resting mix has four points of room, not
   * the sixteen a contrast-only reading would suggest.
   *
   * This is the assertion that stops "lifting the accents gave us headroom, make the resting fill
   * stronger" from quietly destroying the hover affordance.
   */
  it('the resting mix is below the hover-step wall, and close to it', () => {
    const hoverL = (theme: ArcanumTheme, accentHex: string) =>
      perceptualLightness(mixOklab(theme.bgSurface, accentHex, ACCENT_FILL_HOVER_PERCENT));
    const wall = firstBreach(
      (percent) =>
        worstAt(percent, (theme, accentHex, fill) =>
          Math.abs(hoverL(theme, accentHex) - perceptualLightness(fill)),
        ) < HOVER_STEP_FLOOR,
    );
    expect(wall).toBeGreaterThan(ACCENT_FILL_PERCENT);
    expect(wall).toBeLessThanOrEqual(ACCENT_FILL_PERCENT + 6);
  });
});

/**
 * The ink rule has to reach the *subtree*, not just the control's own class string.
 *
 * `ACTION_INK` is documented as "the one ink an accent-tinted control may use", but a
 * child element can override it. Consider an `accentAction('cyan')` button with two
 * `text-[var(--arc-text-muted)]` spans inside it. Measured on the fills that button
 * actually paints, muted lands at 4.43:1 at rest and 3.45:1 on hover — the control is
 * compliant, its own label is compliant, and the words inside it are not.
 *
 * The legal set is derived by measurement rather than declared: an ink qualifies only
 * if it clears 4.5:1 on both fills, for every accent, in every theme. Today that is
 * `--arc-text-primary` alone (secondary fails 6 of 40 on the hover fill at 4.23,
 * muted fails all 40 at 3.45), so the guard both explains and enforces `ACTION_INK`.
 */
describe('text inside an accent-filled control', () => {
  const RAMP_TOKENS = ['--arc-text-primary', '--arc-text-secondary', '--arc-text-muted'] as const;

  /** Inks clearing the small-text floor on every accent fill at these strengths. */
  const inksClearing = (percents: number[]) =>
    RAMP_TOKENS.filter((token) =>
      themes.every((theme) =>
        ACCENTS.every((accent) =>
          percents.every(
            (percent) =>
              contrastRatio(
                resolve(theme, token),
                mixOklab(theme.bgSurface, resolve(theme, ACCENT_TOKEN[accent]), percent),
              ) >= SMALL_TEXT_FLOOR,
          ),
        ),
      ),
    );

  /**
   * A badge never changes state, so its text only ever meets the resting fill; an
   * action's text also meets the hover fill, which is two points stronger and rules
   * out an ink the badge can legitimately keep. Collapsing the two would either ban
   * `--arc-text-secondary` from badges where it measures 5.70, or permit it on actions
   * where it measures 4.23.
   */
  const BADGE_INKS = inksClearing([ACCENT_FILL_PERCENT]);
  const ACTION_INKS = inksClearing([ACCENT_FILL_PERCENT, ACCENT_FILL_HOVER_PERCENT]);

  /** Class strings that paint an opaque accent fill, however they are spelled. */
  const FILL_USE = /(?:color-mix\(in_oklab,var\(--arc-accent-[a-z]+\)|accentAction\(|accentBadge\(|(?:BADGE_SKIN|ACTION_SKIN|ACCENT_FILL)\.[a-z]+)/g;
  /** ...and the subset of those that also darken on hover. */
  const HOVERS = /(?:accentAction\(|ACTION_SKIN\.|ACCENT_HOVER_FILL\.|hover:bg-\[color-mix)/;

  it('measures which inks each fill can carry, and ACTION_INK names the strict one', () => {
    expect(BADGE_INKS).toEqual(['--arc-text-primary', '--arc-text-secondary', '--arc-text-muted']);
    expect(ACTION_INKS).toEqual(['--arc-text-primary']);
    expect(ACTION_INK).toBe(`text-[var(${ACTION_INKS[0]})]`);
  });

  it('no element inside an accent-filled control overrides the ink to an illegal one', () => {
    const offences: string[] = [];
    for (const file of collectSources(resolvePath(process.cwd(), 'src/app'))) {
      const src = stripComments(readFileSync(file, 'utf8'));
      for (const fill of src.matchAll(FILL_USE)) {
        const scope = jsxElementAt(src, fill.index);
        if (!scope) continue;
        const opening = src.slice(src.lastIndexOf('<', fill.index), fill.index + 400);
        const legal = HOVERS.test(opening) ? ACTION_INKS : BADGE_INKS;
        for (const token of RAMP_TOKENS.filter((t) => !legal.includes(t))) {
          for (const use of scope.inner.matchAll(new RegExp(`text-\\[var\\(${token}\\)\\]`, 'g'))) {
            const carrier = jsxElementAt(scope.inner, use.index);
            // Only descendants that render words owe the small-text floor.
            if (carrier && rendersWords(carrier.inner)) {
              offences.push(`${file.replace(process.cwd() + '/', '')}: ${token} inside ${fill[0]}`);
            }
          }
        }
      }
    }
    expect([...new Set(offences)]).toEqual([]);
  });
});
