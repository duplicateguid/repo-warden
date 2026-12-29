import { describe, expect, it } from 'vitest';

import { anyGlyphById, glyphById, indexGlyphs, oBoost, pluginGlyphById } from './scene';
import { glyphFixture, pluginGlyphFixture, sceneFixture } from './sceneFixture';

describe('glyph lookups', () => {
  const glyph = glyphFixture({ id: 10_001 });
  const plugin = pluginGlyphFixture({ glyphId: 3 });

  it('finds ambient and plugin glyphs by id', () => {
    const s = sceneFixture({ glyphs: [glyph], pGlyphs: [plugin] });
    expect(glyphById(s, 10_001)).toBe(glyph);
    expect(glyphById(s, 3)).toBeUndefined();
    expect(pluginGlyphById(s, 3)).toBe(plugin);
    expect(anyGlyphById(s, 10_001)).toBe(glyph);
    expect(anyGlyphById(s, 3)).toBe(plugin);
    expect(anyGlyphById(s, 99)).toBeUndefined();
  });

  it('forgets removed glyphs and learns new ones when indexed again', () => {
    const s = sceneFixture({ glyphs: [glyph], pGlyphs: [plugin] });
    const next = glyphFixture({ id: 10_002 });
    s.glyphs = [next];
    s.pGlyphs = [];
    indexGlyphs(s);
    expect(glyphById(s, 10_001)).toBeUndefined();
    expect(pluginGlyphById(s, 3)).toBeUndefined();
    expect(glyphById(s, 10_002)).toBe(next);
  });
});

describe('oBoost', () => {
  it.each([
    { lightMode: false, value: 0.1, expected: 0.1 },
    { lightMode: true, value: 0.1, expected: 0.35 },
    { lightMode: true, value: 0.9, expected: 1 },
  ])('turns $value into $expected when lightMode is $lightMode', ({ lightMode, value, expected }) => {
    expect(oBoost(sceneFixture({}, { lightMode }), value)).toBeCloseTo(expected);
  });
});
