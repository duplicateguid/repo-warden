// @vitest-environment node
import { describe, expect, it } from 'vitest';

import { WORKTREE_STATES } from '../api/client';
import { STATE_META } from '../components/familiar/stateMeta';
import { readAppStyles } from '../../testing/appStylesFixture';
import { contrastRatio, formatHexColor, fromOklab, parseHexColor, toOklab } from '../../testing/contrast';
import { TEXT_MIN, NON_TEXT_MIN } from '../../testing/stateContrast';
import { stripComments } from '../../testing/jsxScan';
import { CSS_VAR_MAP, THEMES, type ArcanumTheme } from '../lib/themes';
import { SKINS, type SkinId } from './registry';
import { readSkinStyles } from './skinStylesFixture';

/**
 * Contrast guard for skins that put content on paper.
 *
 * `lib/themes.contrast.test.ts` holds the theme's own surfaces. A paper skin
 * remaps the tokens to inks on a paper ground in CSS, so this reads the
 * stylesheets, computes what each token becomes under every theme and holds
 * those values to the same floors. Nothing here restates a colour value.
 */

type Declarations = Record<string, string>;
type Rules = Map<string, Declarations>;

/** Every innermost rule of a stylesheet by its selector list; a repeated selector merges in order. */
function parseRules(css: string): Rules {
  const rules: Rules = new Map();
  for (const [, selector, body] of stripComments(css).matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const key = selector.slice(selector.lastIndexOf(';') + 1).trim().replace(/\s+/g, ' ');
    const declarations = rules.get(key) ?? {};
    for (const declaration of body.split(';')) {
      const colon = declaration.indexOf(':');
      if (colon > 0) declarations[declaration.slice(0, colon).trim()] = declaration.slice(colon + 1).trim();
    }
    rules.set(key, declarations);
  }
  return rules;
}

const KEYWORDS: Declarations = { black: '#000000', white: '#ffffff' };
const INNERMOST_VAR = /var\(\s*(--[\w-]+)\s*(?:,(?:[^()]|\([^()]*\))*)?\)/;
const INNERMOST_MIX = /color-mix\(\s*in srgb\s*,([^()]*)\)/;

/** `color-mix(in srgb, …)` of two opaque colours, where only the first carries a share. */
function mixSrgb(args: string): string {
  const [first, second] = args.split(',').map((part) => part.trim().split(/\s+/));
  const share = first[1] === undefined ? 0.5 : Number.parseFloat(first[1]) / 100;
  const a = parseHexColor(KEYWORDS[first[0]] ?? first[0]);
  const b = parseHexColor(KEYWORDS[second[0]] ?? second[0]);
  const channel = (i: number) => a[i] * share + b[i] * (1 - share);
  return formatHexColor([channel(0), channel(1), channel(2)]);
}

const DARK_INK = /oklch\(\s*from\s+(#[0-9a-fA-F]{6})\s+([\d.]+)\s+min\(c,\s*([\d.]+)\)\s+h\s*\)/;

/** `oklch(from <colour> <lightness> min(c, <cap>) h)`: the colour's hue at a set lightness and capped chroma. */
function atLightness(hex: string, lightness: number, cap: number): string {
  const [, a, b] = toOklab(hex);
  const scale = Math.min(1, cap / (Math.hypot(a, b) || 1));
  return fromOklab([lightness, a * scale, b * scale]);
}

/** Evaluate `var()`, `color-mix()` and the dark-ink `oklch()` in a value, innermost first. */
function evaluate(value: string, lookup: (name: string) => string): string {
  let result = value;
  for (let match = INNERMOST_VAR.exec(result); match; match = INNERMOST_VAR.exec(result)) {
    result = result.replace(match[0], () => lookup(match![1]));
  }
  for (let match = INNERMOST_MIX.exec(result); match; match = INNERMOST_MIX.exec(result)) {
    result = result.replace(match[0], mixSrgb(match[1]));
  }
  for (let match = DARK_INK.exec(result); match; match = DARK_INK.exec(result)) {
    result = result.replace(match[0], atLightness(match[1], Number(match[2]), Number(match[3])));
  }
  return result;
}

/**
 * The computed value of a custom property on an element. What the element does
 * not declare it inherits already computed from the root, as in the browser.
 */
function computed(element: Declarations, root: Declarations): (name: string) => string {
  const inherited = (name: string): string => {
    const value = root[name];
    if (value === undefined) throw new Error(`${name} is not defined`);
    return evaluate(value, inherited);
  };
  const own = (name: string): string => (name in element ? evaluate(element[name], own) : inherited(name));
  return own;
}

const rulesBySkin = new Map(Object.values(SKINS).map(({ id }) => [id, parseRules(readSkinStyles(id))]));
const rulesOf = (skin: SkinId): Rules => rulesBySkin.get(skin)!;

const appRules = parseRules(readAppStyles());

/** One element on paper: its extra card rules, and whether it has hover rows. */
interface PaperElement {
  name: string;
  selectors: (skin: SkinId) => string[];
  hovers: boolean;
  /** Takes the skin's dark-theme panel rule when it has one. */
  night?: boolean;
}

const scoped = (skin: SkinId, selector: string) => `[data-skin='${skin}'] ${selector}`;
const CARD_FROZEN = '.arc-paper-card[data-frozen]';
const CARD_SICK = '.arc-paper-card[data-sick]';
const CARD_BLOCKED = '.arc-paper-card[data-blocked]';
const CARD_CRITICAL = ".arc-paper-card[data-sick='critical']";

const ELEMENTS: PaperElement[] = [
  { name: 'panel', selectors: (skin) => [scoped(skin, '.arc-surface')], hovers: true, night: true },
  { name: 'card', selectors: () => [], hovers: true },
  { name: 'frozen card', selectors: (skin) => [scoped(skin, CARD_FROZEN)], hovers: false },
  { name: 'sick card', selectors: (skin) => [scoped(skin, CARD_SICK)], hovers: false },
  { name: 'critical card', selectors: (skin) => [scoped(skin, CARD_SICK), scoped(skin, CARD_CRITICAL)], hovers: false },
  { name: 'blocked card', selectors: (skin) => [scoped(skin, CARD_BLOCKED)], hovers: false },
];

const paperSelector = (skin: SkinId) => `${scoped(skin, '.arc-paper')}, ${scoped(skin, '.arc-surface')}`;
const lightSelector = (skin: SkinId) =>
  `html:not(.dark) :is(${scoped(skin, '.arc-paper')}), html:not(.dark) :is(${scoped(skin, '.arc-surface')})`;

/** The panels of a dark theme, where a skin gives them a ground of their own. */
const nightSelector = (skin: SkinId) =>
  `html.dark :is(${scoped(skin, '.arc-surface')}, ${scoped(skin, '.arc-slip')}, ${scoped(skin, '.arc-rail-strip')})`;

function declarationsOf(rules: Rules, selector: string): Declarations {
  const found = rules.get(selector);
  if (!found) throw new Error(`no rule for ${selector}`);
  return found;
}

/** The token values of one kind of paper element under a skin and theme. */
function paperTokens(skin: SkinId, theme: ArcanumTheme, element: PaperElement): (name: string) => string {
  const rules = rulesOf(skin);
  const themeValues = Object.fromEntries(CSS_VAR_MAP.map(([name, key]) => [name, theme[key] as string]));
  const root: Declarations = {
    ...declarationsOf(appRules, ':root'),
    ...(theme.light ? {} : appRules.get('.dark')),
    ...declarationsOf(rules, ':root'),
    ...themeValues,
  };
  const night = !theme.light && element.night && rules.has(nightSelector(skin)) ? [nightSelector(skin)] : [];
  const selectors = [paperSelector(skin), ...(theme.light ? [lightSelector(skin)] : []), ...night, ...element.selectors(skin)];
  const own = Object.assign({}, ...selectors.map((selector) => declarationsOf(rules, selector)));
  return computed(own, root);
}

/** Accents the app paints words in (see the derived set in themes.contrast.test.ts). */
const TEXT_ACCENTS = ['blue', 'cyan', 'purple', 'green', 'gold', 'red', 'orange'].map((n) => `--arc-accent-${n}`);
const GRAPHIC_ACCENTS = ['--arc-accent-teal', '--arc-accent-bright'];

const INKS = [
  '--arc-text-primary',
  '--arc-text-secondary',
  '--arc-text-muted',
  '--arc-text-tertiary',
  '--foreground',
  '--muted-foreground',
  ...TEXT_ACCENTS,
];
const MARKS = ['--ring', ...GRAPHIC_ACCENTS];
/** Edges of panels and controls; on a hovered row they are only decoration. */
const EDGES = ['--arc-border', '--border', '--input'];
const CONTROL_PAIRS = [
  ['--card-foreground', '--card'],
  ['--foreground', '--background'],
  ['--primary-foreground', '--primary'],
  ['--secondary-foreground', '--secondary'],
  ['--muted-foreground', '--muted'],
  ['--accent-foreground', '--accent'],
];

/** The colour of every worktree state glyph. */
const GLYPH_COLOURS = WORKTREE_STATES.map((state) => STATE_META[state].colorVar);
/** The grounds of an open page, where the worktree tables are drawn without paper. */
const PAGE_GROUNDS = ['--arc-bg-deep', '--arc-bg-alt', '--arc-bg-surface', '--arc-bg-hover'];

/** The pairs that fall under their floor, described so a failure names them. */
function failures(tokens: (name: string) => string, names: string[], ground: string, floor: number): string[] {
  return names
    .map((name) => ({ name, ratio: contrastRatio(tokens(name), tokens(ground)) }))
    .filter(({ ratio }) => ratio < floor)
    .map(({ name, ratio }) => `${name} ${tokens(name)} on ${ground} ${tokens(ground)}: ${ratio.toFixed(2)} < ${floor}`);
}

const paperSkins = Object.values(SKINS).filter((skin) => skin.paperGround);
const cases = paperSkins.flatMap((skin) =>
  Object.values(THEMES).flatMap((theme) =>
    ELEMENTS.map((element) => ({
      skin: skin.id,
      theme: theme.id,
      element: element.name,
      grounds: element.hovers ? ['--arc-paper', '--arc-bg-hover'] : ['--arc-paper'],
      tokens: () => paperTokens(skin.id, theme, element),
    })),
  ),
);

describe('paper skins clear the contrast floors in every theme', () => {
  it('has cases to run for every paper skin and theme', () => {
    expect(paperSkins.length).toBeGreaterThan(0);
    expect(cases).toHaveLength(paperSkins.length * Object.keys(THEMES).length * ELEMENTS.length);
  });

  it.each(cases)('$skin, $theme, $element: inks and text accents are at least 4.5:1', ({ tokens, grounds }) => {
    const values = tokens();
    expect(grounds.flatMap((ground) => failures(values, INKS, ground, TEXT_MIN))).toEqual([]);
  });

  it.each(cases)('$skin, $theme, $element: marks and edges are at least 3:1', ({ tokens, grounds }) => {
    const values = tokens();
    expect(grounds.flatMap((ground) => failures(values, MARKS, ground, NON_TEXT_MIN))).toEqual([]);
    expect(failures(values, EDGES, '--arc-paper', NON_TEXT_MIN)).toEqual([]);
  });

  it.each(cases)('$skin, $theme, $element: shared controls keep their labels readable', ({ tokens }) => {
    const values = tokens();
    expect(CONTROL_PAIRS.flatMap(([ink, fill]) => failures(values, [ink], fill, TEXT_MIN))).toEqual([]);
  });

  it.each(cases)('$skin, $theme, $element: the band of a blocked repository is at least 4.5:1', ({ tokens }) => {
    expect(failures(tokens(), ['--arc-bg-deep'], '--arc-accent-red', TEXT_MIN)).toEqual([]);
  });

  it.each(paperSkins)('$id: a dark-theme panel ground is the rule the panel cases measure', ({ id }) => {
    const grounds = [...rulesOf(id)].filter(([selector, own]) => selector.startsWith('html.dark') && '--arc-paper' in own);
    expect(grounds.map(([selector]) => selector).filter((selector) => selector !== nightSelector(id))).toEqual([]);
  });

  it.each(paperSkins)('$id draws the whole-card focus ring in the theme ink, on the page', ({ id }) => {
    const ring = declarationsOf(rulesOf(id), scoped(id, '.arc-paper-card > button:focus-visible'));
    expect(ring['outline-color']).toBe('var(--arc-raw-text-primary)');
  });
});

describe('a blocked repository on a panel', () => {
  it.each(Object.values(THEMES))('$id: its band and its headline are at least 4.5:1', (theme) => {
    const values = Object.fromEntries(CSS_VAR_MAP.map(([name, key]) => [name, theme[key] as string]));
    const token = (name: string) => values[name];
    expect(failures(token, ['--arc-bg-deep'], '--arc-accent-red', TEXT_MIN)).toEqual([]);
    expect(failures(token, ['--arc-accent-red'], '--arc-bg-surface', TEXT_MIN)).toEqual([]);
  });
});

describe('worktree state glyphs clear the non-text floor', () => {
  it('has a colour for every state', () => {
    expect(GLYPH_COLOURS).toHaveLength(7);
  });

  it.each(Object.values(THEMES))('$id: on the open page', (theme) => {
    const values = Object.fromEntries(CSS_VAR_MAP.map(([name, key]) => [name, theme[key] as string]));
    const token = (name: string) => values[name];
    expect(PAGE_GROUNDS.flatMap((ground) => failures(token, GLYPH_COLOURS, ground, NON_TEXT_MIN))).toEqual([]);
  });

  it.each(cases)('$skin, $theme, $element: inked on parchment', ({ tokens, grounds }) => {
    const values = tokens();
    expect(grounds.flatMap((ground) => failures(values, GLYPH_COLOURS, ground, NON_TEXT_MIN))).toEqual([]);
  });
});

describe('the stylesheet evaluator', () => {
  const root = { '--ink': '#000000', '--alias': 'var(--ink)', '--paper': '#ffffff', '--share': '25%' };

  it.each([
    ['a hex colour', '#123456', '#123456'],
    ['a share taken from a variable', 'color-mix(in srgb, var(--ink) var(--share), var(--paper))', '#bfbfbf'],
    ['an even mix with a keyword', 'color-mix(in srgb, white, black)', '#808080'],
    ['a nested mix', 'color-mix(in srgb, color-mix(in srgb, white 0%, black) 50%, white)', '#808080'],
    ['a variable with a fallback', 'var(--ink, oklch(0.1 0 0))', '#000000'],
  ])('computes %s', (_what, value, expected) => {
    expect(computed({ '--x': value }, root)('--x')).toBe(expected);
  });

  it('computes an inherited variable on the root, not on the element', () => {
    expect(computed({ '--ink': '#ff0000' }, root)('--alias')).toBe('#000000');
  });

  it('fails on a variable nothing defines', () => {
    expect(() => computed({}, root)('--missing')).toThrow('--missing is not defined');
  });

  it('fails on a missing rule rather than measuring nothing', () => {
    expect(() => declarationsOf(new Map(), '.gone')).toThrow('no rule for .gone');
  });
});
