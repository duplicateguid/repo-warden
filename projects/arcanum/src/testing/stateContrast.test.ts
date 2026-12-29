// @vitest-environment node
import { describe, expect, it } from 'vitest';

import { contrastRatio, mixOklab, parseHexColor } from './contrast';
import {
  NON_TEXT_MIN,
  TEXT_MIN,
  expectSeparableInAllThemes,
  fillSpec,
  measureAcrossThemes,
  resolveColor,
  resolveToken,
  type ColorSpec,
} from './stateContrast';
import { THEMES } from '../app/lib/themes';

const THEME_COUNT = Object.keys(THEMES).length;

describe('resolveToken', () => {
  it.each([
    ['--arc-bg-deep', 'bgDeep'],
    ['--arc-bg-surface', 'bgSurface'],
    ['--arc-border', 'border'],
    ['--arc-text-primary', 'textPrimary'],
    ['--arc-accent-purple', 'accentPurple'],
    ['--arc-accent-cyan', 'accentCyan'],
  ] as const)('resolves %s from the theme itself', (token, key) => {
    for (const theme of Object.values(THEMES)) {
      expect(resolveToken(theme, token)).toBe(theme[key]);
    }
  });

  it('names the known tokens when given one that does not exist', () => {
    expect(() => resolveToken(THEMES['tokyo-night'], '--arc-nope')).toThrow(
      /Unknown theme token --arc-nope/,
    );
    expect(() => resolveToken(THEMES['tokyo-night'], '--arc-nope')).toThrow(/--arc-bg-deep/);
  });
});

describe('resolveColor', () => {
  it('passes a bare token through', () => {
    const theme = THEMES.synthwave;
    expect(resolveColor(theme, { token: '--arc-accent-gold' })).toBe(theme.accentGold);
  });

  it('composes a mix exactly as CSS color-mix(in oklab) does', () => {
    const theme = THEMES['neon-arcana'];
    const spec: ColorSpec = {
      mix: { base: '--arc-bg-surface', with: '--arc-accent-cyan', percent: 24 },
    };
    expect(resolveColor(theme, spec)).toBe(mixOklab(theme.bgSurface, theme.accentCyan, 24));
  });

  it.each([0, 12, 50, 100])('honours a %i%% mix', (percent) => {
    const theme = THEMES.arcanum;
    const mixed = resolveColor(theme, {
      mix: { base: '--arc-bg-deep', with: '--arc-accent-red', percent },
    });
    expect(mixed).toBe(mixOklab(theme.bgDeep, theme.accentRed, percent));
  });

  it('anchors the mix endpoints to the named base and target', () => {
    const theme = THEMES.synthwave;
    const at0 = resolveColor(theme, {
      mix: { base: '--arc-bg-deep', with: '--arc-accent-red', percent: 0 },
    });
    const at100 = resolveColor(theme, {
      mix: { base: '--arc-bg-deep', with: '--arc-accent-red', percent: 100 },
    });
    expect(contrastRatio(at0, theme.bgDeep)).toBeCloseTo(1, 2);
    expect(contrastRatio(at100, theme.accentRed)).toBeCloseTo(1, 2);
  });

  /**
   * The endpoints pin the *direction* of the blend. A reversed one stays between the
   * two colours, so the betweenness sweep below passes it; at 0% it returns the source
   * instead of the backdrop, which this sees.
   *
   * It also catches rounding on a 0-255 scale: the composite works on 0-1 fractions, so
   * rounding makes every channel 0 or 1.
   */
  it('anchors the alpha endpoints to the backdrop and the source', () => {
    const theme = THEMES.synthwave;
    const at0 = resolveColor(theme, {
      alpha: { over: '--arc-bg-deep', with: '--arc-accent-red', percent: 0 },
    });
    const at100 = resolveColor(theme, {
      alpha: { over: '--arc-bg-deep', with: '--arc-accent-red', percent: 100 },
    });
    expect(at0).toBe(theme.bgDeep);
    expect(at100).toBe(theme.accentRed);
  });

  /**
   * Betweenness catches nothing today that the endpoints and the closeness sweep do
   * not. Keep it: it holds at every alpha and contains no constant, while the closeness
   * sweep is tuned to a 12% wash and has to be rewritten when the wash changes.
   *
   * A branded channel type cannot replace these: arithmetic on it returns a plain
   * `number`, so the type rejects correct and wrong code alike.
   */
  it.each([0, 12, 40, 88, 100])('keeps every channel between backdrop and source at %i%%', (percent) => {
    for (const theme of Object.values(THEMES)) {
      const washed = parseHexColor(
        resolveColor(theme, {
          alpha: { over: '--arc-bg-deep', with: '--arc-accent-cyan', percent },
        }),
      );
      const backdrop = parseHexColor(theme.bgDeep);
      const source = parseHexColor(theme.accentCyan);
      washed.forEach((channel, i) => {
        const lo = Math.min(backdrop[i], source[i]);
        const hi = Math.max(backdrop[i], source[i]);
        expect(channel).toBeGreaterThanOrEqual(lo - 1 / 255);
        expect(channel).toBeLessThanOrEqual(hi + 1 / 255);
      });
    }
  });

  it('stays close to the backdrop at a 12% wash in every theme', () => {
    for (const theme of Object.values(THEMES)) {
      const washed = resolveColor(theme, {
        alpha: { over: '--arc-bg-deep', with: '--arc-accent-cyan', percent: 12 },
      });
      expect(contrastRatio(washed, theme.bgDeep)).toBeLessThan(1.6);
    }
  });

  /**
   * The two models are different operations, so a spec that names the wrong one
   * is wrong quietly. Pinning that they disagree is what stops `alpha` from
   * being silently reimplemented as `mix`.
   */
  it('does not agree with the equivalent oklab mix', () => {
    const theme = THEMES.synthwave;
    const washed = resolveColor(theme, {
      alpha: { over: '--arc-bg-deep', with: '--arc-accent-cyan', percent: 12 },
    });
    const mixed = resolveColor(theme, {
      mix: { base: '--arc-bg-deep', with: '--arc-accent-cyan', percent: 12 },
    });
    expect(washed).not.toBe(mixed);
  });
});

describe('fillSpec', () => {
  it('reads a Tailwind alpha wash as an alpha composite over the named backdrop', () => {
    expect(fillSpec('rounded bg-[var(--arc-accent-cyan)]/12 outline', '--arc-bg-deep')).toEqual({
      alpha: { over: '--arc-bg-deep', with: '--arc-accent-cyan', percent: 12 },
    });
  });

  /**
   * A literal `color-mix` names its own base, so the backdrop argument is not
   * consulted — an opaque fill does not composite onto anything.
   */
  it('reads a literal color-mix as a mix against the base it names', () => {
    expect(
      fillSpec(
        'border bg-[color-mix(in_oklab,var(--arc-accent-gold)_12%,var(--arc-bg-surface))] text-x',
        '--arc-bg-deep',
      ),
    ).toEqual({ mix: { base: '--arc-bg-surface', with: '--arc-accent-gold', percent: 12 } });
  });

  /**
   * A class that cannot be read must stop the suite. A default would give a plausible
   * number measured off the wrong model.
   */
  it.each([
    ['no background at all', 'text-[var(--arc-text-primary)] outline-dashed'],
    ['a bare token background', 'bg-[var(--arc-bg-deep)]'],
    ['an opacity utility with no fill', 'opacity-50'],
  ])('throws on %s', (_name, className) => {
    expect(() => fillSpec(className, '--arc-bg-deep')).toThrow(TypeError);
  });

  /**
   * Variant fills are not resting fills. Unanchored, the first *recognised* fill
   * wins wherever it sits, so a `hover:` or `dark:` fill is returned as the
   * resting one — wrong token, wrong backdrop, wrong percent, and no throw,
   * because the result is a perfectly plausible colour. That is the same silent
   * wrong-fill selection this helper exists to prevent, relocated into the parser.
   */
  it.each([
    [
      'a hover mix alongside a resting alpha wash',
      'bg-[var(--arc-accent-cyan)]/12 hover:bg-[color-mix(in_oklab,var(--arc-accent-red)_40%,var(--arc-bg-alt))]',
      { alpha: { over: '--arc-bg-deep', with: '--arc-accent-cyan', percent: 12 } },
    ],
  ])('ignores %s', (_name, className, expected) => {
    expect(fillSpec(className, '--arc-bg-deep')).toEqual(expected);
  });

  it.each([
    ['a lone hover alpha fill', 'hover:bg-[var(--arc-accent-red)]/40'],
    [
      'a lone dark mix fill',
      'dark:bg-[color-mix(in_oklab,var(--arc-accent-red)_40%,var(--arc-bg-alt))]',
    ],
  ])('throws on %s, since it is not a resting fill', (_name, className) => {
    expect(() => fillSpec(className, '--arc-bg-deep')).toThrow(TypeError);
  });

  /**
   * Two resting fills cannot be disambiguated, and picking one is the guess this
   * helper replaced. Throw-rather-than-default already covers "no fill"; this
   * extends it to "too many".
   */
  it('throws when more than one resting fill is present', () => {
    expect(() =>
      fillSpec(
        'bg-[var(--arc-accent-cyan)]/12 bg-[var(--arc-accent-red)]/40',
        '--arc-bg-deep',
      ),
    ).toThrow(/ambiguous/);
  });

  /**
   * Pins the known false positive so it is a documented decision rather than a
   * surprise. Counting occurrences rather than distinct fills means a duplicated
   * class throws even though it is unambiguous; de-duplicating first would
   * require deciding when two fills are "the same", which is the guess this
   * helper exists to remove. Loud and immediately fixable beats correct-by-guess.
   */
  it('throws on a duplicated identical fill, since it counts occurrences', () => {
    expect(() =>
      fillSpec(
        'rounded bg-[var(--arc-accent-cyan)]/12 outline bg-[var(--arc-accent-cyan)]/12',
        '--arc-bg-deep',
      ),
    ).toThrow(/ambiguous/);
  });
});

describe('measureAcrossThemes', () => {
  it('reports every theme, once', () => {
    const rows = measureAcrossThemes({
      what: 'ink from its surface',
      a: { token: '--arc-text-primary' },
      b: { token: '--arc-bg-surface' },
    });
    expect(rows).toHaveLength(THEME_COUNT);
    expect(new Set(rows.map((row) => row.theme)).size).toBe(THEME_COUNT);
    expect(rows.map((row) => row.theme).sort()).toEqual(Object.keys(THEMES).sort());
  });

  it('is symmetric, because contrast ratio is', () => {
    const forward = measureAcrossThemes({
      what: 'a from b',
      a: { token: '--arc-text-primary' },
      b: { token: '--arc-bg-deep' },
    });
    const backward = measureAcrossThemes({
      what: 'b from a',
      a: { token: '--arc-bg-deep' },
      b: { token: '--arc-text-primary' },
    });
    expect(forward.map((row) => row.ratio)).toEqual(backward.map((row) => row.ratio));
  });

  it.each([
    ['default non-text floor', undefined, NON_TEXT_MIN],
    ['explicit text floor', TEXT_MIN, TEXT_MIN],
  ])('applies the %s', (_label, min, effective) => {
    const rows = measureAcrossThemes({
      what: 'muted ink from its surface',
      a: { token: '--arc-text-muted' },
      b: { token: '--arc-bg-surface' },
      min,
    });
    for (const row of rows) {
      expect(row.passes).toBe(row.ratio >= effective);
    }
  });

  it('reports a token against itself as 1:1 and failing', () => {
    const rows = measureAcrossThemes({
      what: 'a state that was never encoded at all',
      a: { token: '--arc-bg-surface' },
      b: { token: '--arc-bg-surface' },
    });
    expect(rows.every((row) => row.ratio === 1)).toBe(true);
    expect(rows.every((row) => !row.passes)).toBe(true);
  });
});

describe('expectSeparableInAllThemes', () => {
  it('returns the measurements when every theme clears the floor', () => {
    const rows = expectSeparableInAllThemes({
      what: 'primary ink from the deep background',
      a: { token: '--arc-text-primary' },
      b: { token: '--arc-bg-deep' },
    });
    expect(rows).toHaveLength(THEME_COUNT);
    expect(rows.every((row) => row.passes)).toBe(true);
  });

  it('throws a table naming the failing themes and both colours', () => {
    let message = '';
    try {
      expectSeparableInAllThemes({
        what: 'a selected card from a resting one',
        a: { token: '--arc-accent-purple' },
        b: { token: '--arc-border' },
      });
    } catch (error) {
      message = (error as Error).message;
    }
    expect(message).toContain('a selected card from a resting one');
    expect(message).toContain('--arc-accent-purple');
    expect(message).toContain('--arc-border');
    expect(message).toContain('arcanum');
    expect(message).toMatch(/\d+ of 7 themes fall under 3:1/);
    expect(message).toContain('FAIL');
  });

  it('describes a mix in the failure message the way CSS spells it', () => {
    let message = '';
    try {
      expectSeparableInAllThemes({
        what: 'a tinted surface from its own base',
        a: { mix: { base: '--arc-bg-surface', with: '--arc-accent-cyan', percent: 12 } },
        b: { token: '--arc-bg-surface' },
      });
    } catch (error) {
      message = (error as Error).message;
    }
    expect(message).toContain('color-mix(in oklab, --arc-accent-cyan 12%, --arc-bg-surface)');
  });

  it('points at the structural channel rather than demanding a louder colour', () => {
    let message = '';
    try {
      expectSeparableInAllThemes({
        what: 'two fills that were never meant to differ',
        a: { token: '--arc-bg-surface' },
        b: { token: '--arc-bg-surface' },
      });
    } catch (error) {
      message = (error as Error).message;
    }
    expect(message).toContain('thickness, silhouette, glyph, position or text');
  });
});
