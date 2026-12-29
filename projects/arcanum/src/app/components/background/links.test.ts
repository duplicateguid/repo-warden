import { describe, expect, it, vi } from 'vitest';

import { drawConnections, getConnections, isPluginGlyphId } from './links';
import { glyphFixture, pluginGlyphFixture, sceneFixture } from './sceneFixture';
import { DEFAULT_LAYERS } from './types';

const ambient = (id: number, x: number) => glyphFixture({ id, x });
const plugin = (glyphId: number, x: number) => pluginGlyphFixture({ glyphId, x });

describe('drawConnections', () => {
  it.each([
    { name: 'two ambient glyphs', glyphs: [ambient(10_000, 0), ambient(10_001, 50)], pGlyphs: [], width: 1.6, dashed: false },
    { name: 'a plugin and an ambient glyph', glyphs: [ambient(10_000, 0)], pGlyphs: [plugin(0, 50)], width: 2.2, dashed: false },
    { name: 'two plugins', glyphs: [], pGlyphs: [plugin(0, 0), plugin(1, 50)], width: 2.8, dashed: true },
  ])('draws $name in their own style', ({ glyphs, pGlyphs, width, dashed }) => {
    const s = sceneFixture({ glyphs, pGlyphs });
    const connections = getConnections(s);
    expect(connections).toHaveLength(1);
    drawConnections(s, 0, connections);
    expect(s.ctx.stroke).toHaveBeenCalledTimes(1);
    expect(s.ctx.lineWidth).toBe(width);
    expect(s.ctx.setLineDash).toHaveBeenCalledTimes(dashed ? 2 : 0);
  });

  it('keeps the opacity out of the colour, so that lines of one colour share it', () => {
    const s = sceneFixture({ glyphs: [ambient(10_000, 0), ambient(10_001, 50)] });
    let opacity = -1;
    vi.mocked(s.ctx.stroke).mockImplementation(() => { opacity = s.ctx.globalAlpha; });
    drawConnections(s, 0, getConnections(s));
    expect(s.ctx.strokeStyle).toBe('rgb(1,2,3)');
    expect(opacity).toBeGreaterThan(0);
    expect(opacity).toBeLessThan(0.5);
    expect(s.ctx.globalAlpha).toBe(1);
  });

  it('skips a connection whose glyph is gone and one too faint to see', () => {
    const s = sceneFixture({ glyphs: [ambient(10_000, 0), ambient(10_001, 399.9)] });
    drawConnections(s, 0, [[10_000, 77, 5], [10_000, 10_001, 399.9]]);
    expect(s.ctx.stroke).not.toHaveBeenCalled();
  });
});

describe('getConnections', () => {
  it('leaves plugin glyphs out when their layer is off', () => {
    const s = sceneFixture({ glyphs: [ambient(10_000, 0)], pGlyphs: [plugin(0, 50)] }, { layers: { ...DEFAULT_LAYERS, pluginGlyphs: false } });
    expect(getConnections(s)).toEqual([]);
  });
});

describe('isPluginGlyphId', () => {
  it('tells plugin glyphs from ambient ones', () => {
    const s = sceneFixture({ glyphs: [ambient(10_000, 0)], pGlyphs: [plugin(0, 50)] });
    expect(isPluginGlyphId(s, 0)).toBe(true);
    expect(isPluginGlyphId(s, 10_000)).toBe(false);
  });
});
