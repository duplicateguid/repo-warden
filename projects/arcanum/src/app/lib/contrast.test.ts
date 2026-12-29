// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  contrastRatio,
  formatHexColor,
  fromOklab,
  hueDistance,
  mixOklab,
  oklchChroma,
  oklchHue,
  parseHexColor,
  perceptualLightness,
  relativeLuminance,
  toOklab,
} from './contrast';

describe('parseHexColor', () => {
  it.each([
    { name: '6-digit with hash', input: '#ff8000', want: [1, 128 / 255, 0] },
    { name: '6-digit without hash', input: 'ff8000', want: [1, 128 / 255, 0] },
    { name: '3-digit shorthand expands each digit', input: '#f80', want: [1, 136 / 255, 0] },
    { name: 'uppercase', input: '#FFFFFF', want: [1, 1, 1] },
    { name: 'surrounding whitespace', input: '  #000000  ', want: [0, 0, 0] },
  ])('parses $name', ({ input, want }) => {
    expect(parseHexColor(input)).toEqual(want);
  });

  it.each(['', '#', '#12', '#12345', '#1234567', 'rebeccapurple', 'rgb(0,0,0)', '#12345g'])(
    'rejects %s',
    (input) => {
      expect(() => parseHexColor(input)).toThrow(TypeError);
    },
  );
});

describe('formatHexColor', () => {
  it.each([
    { name: 'round-trips a channel triple', input: [1, 0.5, 0] as const, want: '#ff8000' },
    { name: 'clamps above the gamut', input: [1.4, 0, -0.2] as const, want: '#ff0000' },
    { name: 'pads single-digit channels', input: [0, 1 / 255, 0] as const, want: '#000100' },
  ])('$name', ({ input, want }) => {
    expect(formatHexColor(input)).toBe(want);
  });
});

describe('relativeLuminance', () => {
  it.each([
    { hex: '#000000', want: 0 },
    { hex: '#ffffff', want: 1 },
    // Below the sRGB companding knee, so it exercises the linear branch.
    { hex: '#0a0a0a', want: 0.003 },
    { hex: '#808080', want: 0.216 },
  ])('$hex has luminance ≈ $want', ({ hex, want }) => {
    expect(relativeLuminance(hex)).toBeCloseTo(want, 3);
  });
});

describe('contrastRatio', () => {
  it('reports the maximum ratio for black on white', () => {
    expect(contrastRatio('#000000', '#ffffff')).toBeCloseTo(21, 5);
  });

  it('reports 1:1 for a colour against itself', () => {
    expect(contrastRatio('#565f89', '#565f89')).toBeCloseTo(1, 10);
  });

  it('is order-independent', () => {
    expect(contrastRatio('#24283b', '#c0caf5')).toBeCloseTo(contrastRatio('#c0caf5', '#24283b'), 10);
  });

  it('matches the historical low-contrast label regression', () => {
    // The measured regression: --arc-text-muted on --arc-bg-surface, Tokyo Night.
    expect(contrastRatio('#565f89', '#24283b')).toBeCloseTo(2.35, 2);
  });
});

describe('OKLab conversion', () => {
  it.each(['#000000', '#ffffff', '#7dcfff', '#565f89', '#e0af68', '#0a0a0a'])(
    'round-trips %s through OKLab',
    (hex) => {
      expect(fromOklab(toOklab(hex))).toBe(hex);
    },
  );

  it('places white and black at the ends of the lightness axis', () => {
    expect(perceptualLightness('#000000')).toBeCloseTo(0, 6);
    expect(perceptualLightness('#ffffff')).toBeCloseTo(1, 6);
  });

  it('reports neutral opponent axes for greys', () => {
    const [, a, b] = toOklab('#808080');
    expect(a).toBeCloseTo(0, 6);
    expect(b).toBeCloseTo(0, 6);
  });
});

describe('mixOklab', () => {
  it.each([
    { name: '0% keeps the source', percent: 0, want: '#565f89' },
    { name: '100% becomes the target', percent: 100, want: '#a9b1d6' },
    { name: 'clamps negative percentages', percent: -20, want: '#565f89' },
    { name: 'clamps percentages above 100', percent: 140, want: '#a9b1d6' },
  ])('$name', ({ percent, want }) => {
    expect(mixOklab('#565f89', '#a9b1d6', percent)).toBe(want);
  });

  it('lands between its endpoints on the lightness axis', () => {
    const blended = mixOklab('#565f89', '#a9b1d6', 45);
    expect(perceptualLightness(blended)).toBeGreaterThan(perceptualLightness('#565f89'));
    expect(perceptualLightness(blended)).toBeLessThan(perceptualLightness('#a9b1d6'));
  });

  it('is symmetric about the midpoint', () => {
    expect(mixOklab('#1a1b26', '#c0caf5', 50)).toBe(mixOklab('#c0caf5', '#1a1b26', 50));
  });
});

describe('oklchHue', () => {
  it.each([
    { name: 'pure red sits just above the 0° seam', hex: '#ff0000', low: 20, high: 35 },
    { name: 'pure green sits in the green band', hex: '#00ff00', low: 130, high: 150 },
    { name: 'pure blue sits in the blue band', hex: '#0000ff', low: 255, high: 275 },
    { name: 'tokyo-night red reads as red', hex: '#f7768e', low: 0, high: 25 },
    { name: 'rose-pine pine is a teal, not a green', hex: '#31748f', low: 215, high: 240 },
  ])('$name', ({ hex, low, high }) => {
    const hue = oklchHue(hex);
    expect(hue).toBeGreaterThanOrEqual(low);
    expect(hue).toBeLessThanOrEqual(high);
  });

  it.each([
    { name: 'black', hex: '#000000' },
    { name: 'white', hex: '#ffffff' },
    { name: 'mid grey', hex: '#808080' },
  ])('reports NaN for $name rather than a sentinel angle', ({ hex }) => {
    expect(oklchHue(hex)).toBeNaN();
  });

  it.each([
    // The two baselines that sit inside the guard's own 5° tolerance of angle 0.
    { name: 'the since-removed catppuccin-mocha red', baseline: '#f38ba8' },
    { name: 'rose-pine red', baseline: '#eb6f92' },
  ])('a grey never reads as being near $name', ({ baseline }) => {
    // Regression: oklchHue used to return 0 for achromatic colours, and 0 is a
    // real angle only 2.8°/4.2° from these two baselines — so a fully desaturated
    // "red" measured as on-hue and passed. NaN fails the comparison instead.
    expect(hueDistance(oklchHue('#b4b4b4'), oklchHue(baseline))).not.toBeLessThanOrEqual(5);
  });

  it('always returns an angle on [0, 360)', () => {
    for (const hex of ['#ff0000', '#00ffff', '#123456', '#fedcba', '#ff8480']) {
      expect(oklchHue(hex)).toBeGreaterThanOrEqual(0);
      expect(oklchHue(hex)).toBeLessThan(360);
    }
  });

  it('is unchanged by scaling a colour in linear light', () => {
    // How the accent lifts were computed: same hue, more luminance.
    expect(Math.abs(oklchHue('#ff8480') - oklchHue('#ff5555'))).toBeLessThan(5);
  });
});

describe('hueDistance', () => {
  it.each([
    { name: 'identical hues', a: 30, b: 30, want: 0 },
    { name: 'simple difference', a: 30, b: 45, want: 15 },
    { name: 'order does not matter', a: 45, b: 30, want: 15 },
    { name: 'wraps across the 0/360 seam', a: 358, b: 2, want: 4 },
    { name: 'wraps the other way', a: 2, b: 358, want: 4 },
    { name: 'antipodal hues cap at 180', a: 0, b: 180, want: 180 },
    { name: 'never exceeds 180', a: 10, b: 350, want: 20 },
  ])('$name', ({ a, b, want }) => {
    expect(hueDistance(a, b)).toBeCloseTo(want, 6);
  });

  it.each([
    { name: 'first argument', a: Number.NaN, b: 30 },
    { name: 'second argument', a: 30, b: Number.NaN },
    { name: 'both arguments', a: Number.NaN, b: Number.NaN },
  ])('propagates NaN from the $name so the comparison fails closed', ({ a, b }) => {
    const distance = hueDistance(a, b);
    expect(distance).toBeNaN();
    expect(distance).not.toBeLessThanOrEqual(180);
  });
});

describe('oklchChroma', () => {
  it.each([
    { name: 'black is achromatic', hex: '#000000', low: 0, high: 0.001 },
    { name: 'white is achromatic', hex: '#ffffff', low: 0, high: 0.001 },
    { name: 'mid grey is achromatic', hex: '#808080', low: 0, high: 0.001 },
    { name: 'pure red is highly chromatic', hex: '#ff0000', low: 0.25, high: 0.35 },
    { name: 'a shipped signal red clears the floor', hex: '#f38ba8', low: 0.1, high: 0.2 },
    { name: 'the least colourful shipped accent still clears it', hex: '#a3be8c', low: 0.07, high: 0.08 },
  ])('$name', ({ hex, low, high }) => {
    const chroma = oklchChroma(hex);
    expect(chroma).toBeGreaterThanOrEqual(low);
    expect(chroma).toBeLessThanOrEqual(high);
  });

  it('collapses when a colour is desaturated toward grey while its hue holds', () => {
    // The evasion a hue-only guard cannot see: chroma drops by ~7x, hue barely moves.
    const saturated = '#f38ba8';
    const washedOut = '#afa0a4';
    expect(oklchChroma(washedOut)).toBeLessThan(oklchChroma(saturated) / 5);
    expect(hueDistance(oklchHue(saturated), oklchHue(washedOut))).toBeLessThan(5);
  });
});
