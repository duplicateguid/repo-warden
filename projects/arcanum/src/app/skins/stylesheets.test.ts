// @vitest-environment node
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';

import { readAppStyles } from '../lib/appStylesFixture';
import { stripComments } from '../lib/jsxScan';
import { SKINS } from './registry';

// Vitest runs with the package root as cwd (see vitest.config.ts).
const read = (file: string) => readFileSync(resolve(process.cwd(), 'src/styles', file), 'utf8');

const index = read('index.css');
const skins = Object.values(SKINS);
const PAPER = 'arc-paper';

describe('skin stylesheets', () => {
  it.each(skins)('$id ships an imported stylesheet that styles the primitives', ({ id }) => {
    expect(index).toContain(`@import './skins/${id}.css';`);
    const css = read(`skins/${id}.css`);
    for (const name of ['arc-surface', 'arc-surface-header', 'arc-table-head-cell', 'arc-table-cell']) {
      expect(css).toContain(`[data-skin='${id}'] .${name}`);
    }
  });

  it.each(skins)('$id declares a paper ground exactly when its panels are paper', ({ id, paperGround }) => {
    const panelOnPaper = read(`skins/${id}.css`).includes(`[data-skin='${id}'] .${PAPER},\n[data-skin='${id}'] .arc-surface {`);
    expect(panelOnPaper).toBe(paperGround);
  });
});

describe('paper ground and card finish', () => {
  const tarot = read('skins/tarot.css');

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
    const css = read(`skins/${id}.css`);
    expect(css).toContain("[data-tone='danger']");
    expect(css).toContain('accent-red)');
  });
});
