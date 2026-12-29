// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { relative, sep } from 'node:path';
import { collectSources, stripComments } from '../../testing/jsxScan';

/**
 * A view never asks which skin is active: a difference belongs in a primitive, a
 * slot or a field of the skin definition. Otherwise a new skin means editing views.
 */

const ROOT = process.cwd();
const APP = 'src/app';
const SKIN_DIR = `${APP}/skins/`;

/** `skin`, `skin.id`, `appearance.skin`, `skinId`, `useSkin().id`. */
const SKIN_REF = String.raw`(?:\bskin(?:Id|\??\.id)?\b|\buseSkin\(\)\??\.id\b)`;
const COMPARISONS = [
  new RegExp(String.raw`${SKIN_REF}\s*[!=]==?`),
  new RegExp(String.raw`[!=]==?\s*(?:[\w?]+\??\.)*${SKIN_REF}`),
  new RegExp(String.raw`switch\s*\(\s*(?:[\w?]+\??\.)*${SKIN_REF}\s*\)`),
];

const comparesSkinId = (source: string) => COMPARISONS.some((pattern) => pattern.test(source));

describe('skin id comparisons', () => {
  it.each([
    "if (skin === 'tarot') {}",
    "if (skin.id !== 'ledger') {}",
    "const a = appearance.skin == 'tarot';",
    "const a = 'tarot' === appearance.skin;",
    "const a = useSkin().id === 'tarot';",
    'switch (skin.id) {}',
    'const a = skinId === chosen;',
  ])('flags %s', (source) => {
    expect(comparesSkinId(source)).toBe(true);
  });

  it.each([
    "const tarot = cardStyle === 'tarot';",
    'const { cardStyle } = useSkin();',
    'setAppearance({ skin });',
    'value={appearance.skin}',
  ])('allows %s', (source) => {
    expect(comparesSkinId(source)).toBe(false);
  });

  it('finds none outside the skins folder', () => {
    const offenders = collectSources(APP)
      .map((file) => relative(ROOT, file).split(sep).join('/'))
      .filter((file) => !file.startsWith(SKIN_DIR))
      .filter((file) => comparesSkinId(stripComments(readFileSync(file, 'utf8'))));
    expect(offenders).toEqual([]);
  });
});
