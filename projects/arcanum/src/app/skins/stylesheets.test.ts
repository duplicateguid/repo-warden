// @vitest-environment node
import { describe, expect, it } from 'vitest';

import { readAppStyles } from '../../testing/appStylesFixture';
import { stripComments } from '../../testing/jsxScan';
import { SKINS, type SkinId } from './registry';
import { importedSkinSheets, readSkinStyles, skinOfSheet, skinSheetFiles } from './skinStylesFixture';

const skins = Object.values(SKINS);
const PAPER = 'arc-paper';

describe('skin stylesheets', () => {
  it('imports every sheet once, and each belongs to a skin', () => {
    expect(importedSkinSheets().sort()).toEqual(skinSheetFiles().sort());
    expect(skinSheetFiles().filter((file) => skinOfSheet(file) === undefined)).toEqual([]);
  });

  it.each([
    ['night.css', 'night'],
    ['night-cards.css', 'night'],
    ['night-sky.css', 'night-sky'],
    ['night-sky-cards.css', 'night-sky'],
    ['nightfall.css', undefined],
  ])('gives %s to the skin %s', (file, owner) => {
    expect(skinOfSheet(file, ['night', 'night-sky'])).toBe(owner);
  });

  it('fails on a skin without a sheet rather than reading nothing', () => {
    expect(() => readSkinStyles('gone' as SkinId)).toThrow('no stylesheet for the skin gone');
  });

  it.each(skins)('$id ships an imported stylesheet that styles the primitives', ({ id }) => {
    expect(importedSkinSheets()).toContain(`${id}.css`);
    const css = readSkinStyles(id);
    for (const name of ['arc-surface', 'arc-surface-header', 'arc-table-head-cell', 'arc-table-cell']) {
      expect(css).toContain(`[data-skin='${id}'] .${name} {`);
    }
  });

  it.each(skins)('$id declares a paper ground exactly when its panels are paper', ({ id, paperGround }) => {
    const panelOnPaper = readSkinStyles(id).includes(`[data-skin='${id}'] .${PAPER},\n[data-skin='${id}'] .arc-surface {`);
    expect(panelOnPaper).toBe(paperGround);
  });
});

describe('paper ground and card finish', () => {
  const tarot = readSkinStyles('tarot');

  it('keeps one parchment for the dark themes', () => {
    expect(tarot).toContain('--arc-paper-warm: #d9cdb6;');
  });

  it('gives no card behaviour to plain paper', () => {
    expect(tarot).not.toMatch(/\.arc-paper(:hover|:has|\[data-)/);
    expect(tarot).toContain('.arc-paper-card:hover');
  });

  it('scopes every paper and card rule to the skin', () => {
    const selectors = [...stripComments(tarot).matchAll(/([^{}]+)\{[^{}]*\}/g)]
      .flatMap(([, list]) => list.split(',\n'))
      .map((selector) => selector.trim())
      .filter((selector) => selector.includes('.arc-'));
    expect(selectors.length).toBeGreaterThan(0);
    expect(selectors.filter((selector) => !selector.includes("[data-skin='tarot']"))).toEqual([]);
  });

  it('stretches the paper on cards and tiles it at a fixed size on panels', () => {
    expect(tarot).toContain("url('../../assets/tarot-paper.webp') center / 100% 100%");
    expect(tarot).toContain("url('../../assets/tarot-paper-tile.webp')");
    expect(tarot).toContain('background-size: auto, 330px 330px, auto;');
  });

  it('keeps panel content clear of the corner ornaments, except where a panel has no padding', () => {
    expect(tarot).toContain("[data-skin='tarot'] .arc-surface:not(.p-0) {\n  padding: 0.875rem 1.125rem;\n}");
  });

  it('leaves no Tarot rule behind in the app stylesheets', () => {
    expect(readAppStyles()).not.toContain(PAPER);
  });
});

describe('dangerous cards', () => {
  it.each(skins)('$id gives a danger card and slip a red rim', ({ id }) => {
    const rims = [...stripComments(readSkinStyles(id)).matchAll(/([^{}]+)\{([^{}]*)\}/g)]
      .filter(([, selector]) => ['.arc-entity', '.arc-slip', "[data-tone='danger']"].every((part) => selector.includes(part)))
      .map(([, , body]) => body);
    expect(rims.join('\n')).toMatch(/border(-color)?:[^;]*accent-red\)/);
  });
});
