/**
 * Colour maths for the theme contrast guard.
 *
 * Arcanum ships seven themes plus a light mode and PRODUCT.md sets a hard
 * accessibility floor: body text ≥4.5:1 against its actual surface, large/bold
 * text and non-text indicators ≥3:1. Eyeballing that across 7 themes × 4 text
 * roles × 4 surfaces is not a thing a human does reliably, so the ratios are
 * computed here and asserted in `themes.contrast.test.ts`. Raising a token by
 * hand can no longer silently drop a pair below the floor.
 *
 * Two colour spaces are needed:
 *   - sRGB relative luminance (WCAG 2.x) for the contrast ratio itself.
 *   - OKLab for perceptually even mixing, mirroring the `color-mix(in oklab, …)`
 *     that `styles/theme.css` uses for derived tokens.
 */

/** A colour as sRGB channel fractions in the 0–1 range. */
export type Rgb = readonly [r: number, g: number, b: number];

/** A colour in OKLab: perceptual lightness plus two opponent axes. */
export type Oklab = readonly [l: number, a: number, b: number];

const HEX_PATTERN = /^#?([0-9a-f]{3}|[0-9a-f]{6})$/i;

/**
 * Parse `#rgb` / `#rrggbb` (with or without the `#`) into sRGB fractions.
 *
 * @throws TypeError when the input is not a 3- or 6-digit hex colour. Theme
 * tokens are authored by hand, so a typo should fail the suite loudly rather
 * than silently contribute a black swatch that happens to pass the floor.
 */
export function parseHexColor(hex: string): Rgb {
  const match = HEX_PATTERN.exec(hex.trim());
  if (!match) {
    throw new TypeError(`not a hex colour: ${hex}`);
  }
  const digits = match[1];
  const full = digits.length === 3 ? [...digits].map((d) => d + d).join('') : digits;
  const channel = (i: number) => Number.parseInt(full.slice(i, i + 2), 16) / 255;
  return [channel(0), channel(2), channel(4)];
}

/** Format sRGB fractions back to a lowercase `#rrggbb` string, clamping out-of-gamut values. */
export function formatHexColor([r, g, b]: Rgb): string {
  const byte = (c: number) => Math.round(Math.min(1, Math.max(0, c)) * 255).toString(16).padStart(2, '0');
  return `#${byte(r)}${byte(g)}${byte(b)}`;
}

/** sRGB companding, inverse of the transfer function (WCAG 2.x / IEC 61966-2-1). */
function toLinear(channel: number): number {
  return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
}

/** sRGB companding, forward transfer function. */
function fromLinear(channel: number): number {
  return channel <= 0.0031308 ? 12.92 * channel : 1.055 * channel ** (1 / 2.4) - 0.055;
}

/** WCAG 2.x relative luminance of a hex colour (0 = black, 1 = white). */
export function relativeLuminance(hex: string): number {
  const [r, g, b] = parseHexColor(hex).map(toLinear);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/**
 * WCAG 2.x contrast ratio between two hex colours, always ≥1 and ≤21.
 * Order-independent: `contrastRatio(a, b) === contrastRatio(b, a)`.
 */
export function contrastRatio(a: string, b: string): number {
  const la = relativeLuminance(a);
  const lb = relativeLuminance(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

/** Convert a hex colour to OKLab (Björn Ottosson's matrices). */
export function toOklab(hex: string): Oklab {
  const [r, g, b] = parseHexColor(hex).map(toLinear);
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}

/** Convert OKLab back to a hex colour, clamping to the sRGB gamut. */
export function fromOklab([lightness, aAxis, bAxis]: Oklab): string {
  const l = (lightness + 0.3963377774 * aAxis + 0.2158037573 * bAxis) ** 3;
  const m = (lightness - 0.1055613458 * aAxis - 0.0638541728 * bAxis) ** 3;
  const s = (lightness - 0.0894841775 * aAxis - 1.291485548 * bAxis) ** 3;
  return formatHexColor([
    fromLinear(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s),
    fromLinear(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s),
    fromLinear(-0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s),
  ]);
}

/**
 * Perceptual blend of two hex colours, matching CSS `color-mix(in oklab, from, to <percent>)`.
 *
 * @param percentTo how much of `to` ends up in the result, 0–100.
 */
export function mixOklab(from: string, to: string, percentTo: number): string {
  const weight = Math.min(100, Math.max(0, percentTo)) / 100;
  const a = toOklab(from);
  const b = toOklab(to);
  return fromOklab([
    a[0] + (b[0] - a[0]) * weight,
    a[1] + (b[1] - a[1]) * weight,
    a[2] + (b[2] - a[2]) * weight,
  ]);
}

/** Perceptual lightness (the OKLab L axis) of a hex colour. */
export function perceptualLightness(hex: string): number {
  return toOklab(hex)[0];
}

/**
 * OKLCh chroma (colourfulness) of a hex colour. 0 is a pure grey; the signal
 * accents shipped in `themes.ts` sit between 0.075 and 0.22.
 *
 * Hue alone cannot tell you whether a colour still *reads* as red: desaturating
 * a red toward grey leaves its hue angle almost untouched while destroying the
 * signal. Chroma is the axis that catches that, so a guard on a meaning-carrying
 * colour needs both.
 */
export function oklchChroma(hex: string): number {
  const [, aAxis, bAxis] = toOklab(hex);
  return Math.hypot(aAxis, bAxis);
}

/**
 * OKLCh hue angle of a hex colour, in degrees on [0, 360), or `NaN` when the
 * colour is achromatic.
 *
 * This is the axis that carries *meaning*: red reads as danger, green as success.
 * Lightness and chroma can be traded away to clear a contrast floor, but hue cannot
 * be, so it is the thing worth pinning in a test.
 *
 * A grey has no hue at all — `atan2` on two values that are essentially zero
 * returns noise — so this returns `NaN`, deliberately, rather than a sentinel
 * angle. An earlier version returned 0 here, which was a latent hole: 0 is a
 * *real* angle, and two signal accents shipped at the time sat within 5° of it
 * (the since-removed `catppuccin-mocha` red at 2.8°, `rose-pine` red at 4.2°). Any caller comparing
 * a fully-desaturated colour against those baselines would have measured a tiny
 * distance and passed. `NaN` propagates through {@link hueDistance} and fails
 * every subsequent comparison, so the achromatic case now fails closed no matter
 * where the baseline happens to sit.
 */
export function oklchHue(hex: string): number {
  const [, aAxis, bAxis] = toOklab(hex);
  if (Math.hypot(aAxis, bAxis) < 1e-4) return Number.NaN;
  return ((Math.atan2(bAxis, aAxis) * 180) / Math.PI + 360) % 360;
}

/**
 * Smallest angle between two hues, in degrees on [0, 180].
 *
 * Hue is circular, so a naive subtraction reports 358° for two colours that are
 * 2° apart across the 0/360 seam — which is exactly where reds live.
 *
 * Returns `NaN` if either input is `NaN` (i.e. came from an achromatic colour via
 * {@link oklchHue}). That is intended: `NaN` compares false against every bound,
 * so a caller asserting `hueDistance(...) <= tolerance` fails rather than silently
 * accepting a colour that has no hue to compare.
 */
export function hueDistance(a: number, b: number): number {
  const delta = Math.abs(a - b) % 360;
  return delta > 180 ? 360 - delta : delta;
}
