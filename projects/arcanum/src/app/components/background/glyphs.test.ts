import { describe, expect, it } from 'vitest';

import { GLYPH_COUNT, drawGlyphs, updateGlyphs } from './glyphs';
import { glyphFixture, sceneFixture } from './sceneFixture';

describe('updateGlyphs', () => {
  it('fades an old glyph out and replaces it once it is invisible', () => {
    const old = glyphFixture({ age: 1001, opacity: 0.5 });
    const s = sceneFixture({ glyphs: [old] });
    updateGlyphs(s);
    expect(old.targetOpacity).toBe(0);
    expect(s.glyphs).toContain(old);
    expect(s.glyphs).toHaveLength(GLYPH_COUNT);
    old.opacity = 0.001;
    updateGlyphs(s);
    expect(s.glyphs).not.toContain(old);
    expect(s.glyphs).toHaveLength(GLYPH_COUNT);
  });

  it('turns a glyph back at the edge of the screen', () => {
    const g = glyphFixture({ x: 799, vx: 0.2 });
    updateGlyphs(sceneFixture({ glyphs: [g] }));
    expect(g.x).toBe(790);
    expect(g.vx).toBeLessThan(0);
  });
});

describe('drawGlyphs', () => {
  it.each([
    { name: 'outlines a glyph', glyph: glyphFixture(), strokes: 1, fills: 0 },
    { name: 'also fills an igniting one', glyph: glyphFixture({ ignitionScale: 2 }), strokes: 1, fills: 1 },
    { name: 'skips an invisible one', glyph: glyphFixture({ opacity: 0.001 }), strokes: 0, fills: 0 },
  ])('$name', ({ glyph, strokes, fills }) => {
    const s = sceneFixture({ glyphs: [glyph] });
    drawGlyphs(s, 0);
    expect(s.ctx.stroke).toHaveBeenCalledTimes(strokes);
    expect(s.ctx.fill).toHaveBeenCalledTimes(fills);
  });
});
