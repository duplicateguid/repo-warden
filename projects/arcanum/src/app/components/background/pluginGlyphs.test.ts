import { describe, expect, it } from 'vitest';

import type { InstalledPlugin } from '../../api/client';
import { reconcilePluginGlyphs, updatePluginGlyphs } from './pluginGlyphs';
import { pluginGlyphFixture, sceneFixture } from './sceneFixture';

const plugin = (name: string) => ({ name, type: 'rune', shortDescription: name }) as InstalledPlugin;
const WIDE = { w: 1920, h: 1080 };
const GUTTER = (WIDE.w - 1328) / 2;

describe('reconcilePluginGlyphs', () => {
  it('places new plugins in both gutters beside the content on a wide screen', () => {
    const s = sceneFixture(WIDE, { plugins: ['a', 'b', 'c', 'd'].map(plugin) });
    reconcilePluginGlyphs(s);
    expect(s.pGlyphs.map((pg) => pg.pluginName)).toEqual(['a', 'b', 'c', 'd']);
    expect(s.pGlyphs.filter((pg) => pg.x < GUTTER)).toHaveLength(2);
    expect(s.pGlyphs.filter((pg) => pg.x > WIDE.w - GUTTER)).toHaveLength(2);
  });

  it('keeps an installed plugin, fades a removed one and then drops it', () => {
    const kept = pluginGlyphFixture({ key: 'rune:kept' });
    const removed = pluginGlyphFixture({ key: 'rune:removed', glyphId: 1 });
    const s = sceneFixture({ pGlyphs: [kept, removed] }, { plugins: [plugin('kept')] });
    reconcilePluginGlyphs(s);
    expect(s.pGlyphs).toEqual([kept, removed]);
    expect(removed.targetOpacity).toBe(0);
    removed.opacity = 0.001;
    reconcilePluginGlyphs(s);
    expect(s.pGlyphs).toEqual([kept]);
  });

  it('shows at most twenty plugins', () => {
    const s = sceneFixture(WIDE, { plugins: Array.from({ length: 25 }, (_, i) => plugin(`p${i}`)) });
    reconcilePluginGlyphs(s);
    expect(s.pGlyphs).toHaveLength(20);
  });
});

describe('updatePluginGlyphs', () => {
  it.each([
    { name: 'the left gutter', x: GUTTER + 100, expected: GUTTER - 40 },
    { name: 'the right gutter', x: WIDE.w - 5, expected: WIDE.w - 40 },
  ])('turns a glyph back into $name', ({ x, expected }) => {
    const pg = pluginGlyphFixture({ x, y: 500, vx: 0.05 });
    updatePluginGlyphs(sceneFixture({ ...WIDE, pGlyphs: [pg] }));
    expect(pg.x).toBe(expected);
    expect(pg.vx).toBeLessThan(0);
  });

  it('lets a flash and an ignition die down', () => {
    const pg = pluginGlyphFixture({ flash: 1, ignitionScale: 2 });
    updatePluginGlyphs(sceneFixture({ pGlyphs: [pg] }));
    expect(pg.flash).toBeCloseTo(0.93);
    expect(pg.ignitionScale).toBeCloseTo(1.93);
  });
});
