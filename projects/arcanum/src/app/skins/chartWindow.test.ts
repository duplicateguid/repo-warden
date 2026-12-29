// @vitest-environment node
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';

import { contrastRatio } from '../../testing/contrast';
import { stripComments } from '../../testing/jsxScan';
import { NON_TEXT_MIN, TEXT_MIN } from '../../testing/stateContrast';
import { CSS_VAR_MAP, THEMES, type ArcanumTheme } from '../lib/themes';

/**
 * Contrast guard for the dark window of the Tarot day chart. The colours are
 * read from the stylesheet, so nothing here restates which token it uses.
 */

// Vitest runs with the package root as cwd (see vitest.config.ts).
const read = (file: string) => stripComments(readFileSync(resolve(process.cwd(), 'src/styles', file), 'utf8'));

const css = read('skins/tarot-chart.css');
const WINDOW = "[data-skin='tarot'] .arc-chart-window";
const LIGHT_WINDOW = `html:not(.dark)${WINDOW}`;
const BAR = `${WINDOW} .arc-chart-bar`;

/** The body of the rule whose whole selector is `selector`. */
function rule(selector: string): string {
  const found = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].find(([, head]) => head.trim() === selector);
  if (!found) throw new Error(`no rule for ${selector}`);
  return found[2];
}

/** The theme colours behind every `--arc-raw-*` reference in one declaration. */
function rawColours(body: string, property: string, theme: ArcanumTheme): string[] {
  const value = new RegExp(String.raw`(?:^|;)\s*${property}:([^;]+)`).exec(body)?.[1] ?? '';
  return [...value.matchAll(/var\(--arc-raw-([\w-]+)\)/g)].map(([, token]) => {
    const key = CSS_VAR_MAP.find(([name]) => name === `--arc-${token}`)![1];
    return theme[key] as string;
  });
}

describe('tarot day chart window', () => {
  it('is imported by the stylesheet index', () => {
    expect(read('index.css')).toContain("@import './skins/tarot-chart.css';");
  });

  it('fails on a missing rule rather than measuring nothing', () => {
    expect(() => rule('.gone')).toThrow('no rule for .gone');
  });

  it.each(Object.values(THEMES))('keeps labels and bars readable under $id', (theme) => {
    const grounds = rawColours(rule(theme.light ? LIGHT_WINDOW : WINDOW), 'background', theme);
    const [label] = rawColours(rule(WINDOW), '--arc-text-tertiary', theme);
    const [bar] = rawColours(rule(BAR), 'background-color', theme);

    expect(grounds).toHaveLength(2);
    for (const ground of grounds) {
      expect(contrastRatio(label, ground)).toBeGreaterThanOrEqual(TEXT_MIN);
      expect(contrastRatio(bar, ground)).toBeGreaterThanOrEqual(NON_TEXT_MIN);
    }
  });
});
