import { describe, expect, it, vi } from 'vitest';

import { canvasContextMock } from './canvasFixture';
import { drawArcanePluginShape, drawPluginGlyph, drawPluginShape, facetedGemSegments, pluginHexagonRings, traceSegments } from './pluginShapes';
import { ARCANE_POINTS, ORB_SYMBOLS, arcaneStarStep, diamondPoints, drawArcaneShape, drawGlyphShape, drawShape, fourPointStarPoints, glyphShapePoints, orbSymbol, paintOrbCore, regularPolygonPoints, traceClosedPath } from './shapes';

describe('shape point helpers', () => {
  it.each([
    {
      name: 'regular triangle starts at the supplied angle offset',
      points: () => regularPolygonPoints(0, 0, 10, 3, -Math.PI / 2),
      expected: [{ x: 0, y: -10 }],
      count: 3,
    },
    {
      name: 'diamond applies the default width ratio',
      points: () => diamondPoints(5, 6, 10),
      expected: [
        { x: 5, y: -4 },
        { x: 12, y: 6 },
        { x: 5, y: 16 },
        { x: -2, y: 6 },
      ],
      count: 4,
    },
    {
      name: 'four point star alternates outer and inner radii',
      points: () => fourPointStarPoints(0, 0, 10),
      expected: [
        { x: 0, y: -10 },
        { x: Math.sqrt(4.5), y: -Math.sqrt(4.5) },
      ],
      count: 8,
    },
  ])('$name', ({ points, expected, count }) => {
    const actual = points();
    expect(actual).toHaveLength(count);
    expected.forEach((point, index) => {
      expect(actual[index].x).toBeCloseTo(point.x);
      expect(actual[index].y).toBeCloseTo(point.y);
    });
  });

  it.each([
    ['circle', 0],
    ['triangle', 3],
    ['diamond', 4],
    ['pentagon', 5],
    ['hexagon', 6],
  ] as const)('returns %s glyphs with %i points', (shape, count) => {
    expect(glyphShapePoints(shape, 0, 0, 10)).toHaveLength(count);
  });

  it('returns plugin hexagon rings with outer and inner paths', () => {
    const [outer, inner] = pluginHexagonRings(0, 0, 10);

    expect(outer).toHaveLength(6);
    expect(inner).toHaveLength(6);
    expect(outer[0].x).toBeCloseTo(Math.cos(-Math.PI / 6) * 10);
    expect(outer[0].y).toBeCloseTo(Math.sin(-Math.PI / 6) * 10);
    expect(inner[0]).toEqual({ x: 5.5, y: 0 });
  });

  it('returns faceted gem segments for the horizontal and split facets', () => {
    expect(facetedGemSegments(10, 20, 8)).toEqual([
      [{ x: 7, y: 20 }, { x: 13, y: 20 }],
      [{ x: 10, y: 12 }, { x: 8.2, y: 20 }],
      [{ x: 10, y: 12 }, { x: 11.8, y: 20 }],
      [{ x: 10, y: 28 }, { x: 8.2, y: 20 }],
      [{ x: 10, y: 28 }, { x: 11.8, y: 20 }],
    ]);
  });

  it('traces closed paths, glyph shapes, and plugin shapes onto a canvas context', () => {
    const ctx = canvasContextMock();
    traceClosedPath(ctx, [{ x: 0, y: 0 }, { x: 1, y: 1 }]);
    traceSegments(ctx, [[{ x: 2, y: 3 }, { x: 4, y: 5 }]]);
    drawShape(ctx, 'circle', 10, 20, 5);
    drawShape(ctx, 'diamond', 10, 20, 5);
    drawPluginShape(ctx, 'doubleHex', 10, 20, 5);
    drawPluginShape(ctx, 'facetedGem', 10, 20, 5);
    drawPluginShape(ctx, 'fourPointStar', 10, 20, 5);

    expect(ctx.moveTo).toHaveBeenCalled();
    expect(ctx.lineTo).toHaveBeenCalled();
    expect(ctx.arc).toHaveBeenCalledWith(10, 20, 5, 0, Math.PI * 2);
    expect(ctx.closePath).toHaveBeenCalled();
  });
});

describe('arcane glyph set', () => {
  function ctxMock() {
    return {
      arc: vi.fn(), beginPath: vi.fn(), closePath: vi.fn(), fill: vi.fn(), lineTo: vi.fn(), moveTo: vi.fn(), stroke: vi.fn(),
      fillStyle: '', strokeStyle: '', lineWidth: 0,
    };
  }
  type Ctx = ReturnType<typeof ctxMock>;
  const as2d = (c: Ctx) => c as unknown as CanvasRenderingContext2D;
  const COLOUR = 'rgba(1,2,3,0.5)';

  it.each([[5, 2], [6, 2], [7, 3]])('a %i-point star jumps %i points per chord', (points, step) => {
    expect(arcaneStarStep(points)).toBe(step);
  });

  it.each(['circle', 'pentagon', 'hexagon'] as const)('draws %s as a ring holding a star', (shape) => {
    const ctx = ctxMock();
    drawArcaneShape(as2d(ctx), shape, 0, 0, 10);
    expect(ctx.arc).toHaveBeenCalledTimes(1);
    expect(ctx.arc).toHaveBeenCalledWith(0, 0, 10, 0, Math.PI * 2);
    expect(ctx.lineTo).toHaveBeenCalledTimes(ARCANE_POINTS[shape]);
    expect(ctx.closePath).not.toHaveBeenCalled();
  });

  it.each(['triangle', 'diamond'] as const)('draws %s as a ring holding a polygon and a core', (shape) => {
    const ctx = ctxMock();
    drawArcaneShape(as2d(ctx), shape, 0, 0, 10);
    expect(ctx.arc).toHaveBeenCalledTimes(2);
    expect(ctx.arc).toHaveBeenLastCalledWith(0, 0, 2.5, 0, Math.PI * 2);
    expect(ctx.closePath).toHaveBeenCalledTimes(1);
  });

  it('never draws outside the radius the classic shape uses', () => {
    const ctx = ctxMock();
    drawArcaneShape(as2d(ctx), 'circle', 0, 0, 10);
    for (const [x, y] of [...ctx.moveTo.mock.calls, ...ctx.lineTo.mock.calls]) {
      expect(Math.hypot(x, y)).toBeLessThanOrEqual(10 + 1e-9);
    }
  });

  it('draws a rune as a double ring holding a hexagram', () => {
    const ctx = ctxMock();
    drawArcanePluginShape(as2d(ctx), 'doubleHex', 0, 0, 10);
    expect(ctx.arc).toHaveBeenCalledTimes(2);
    expect(ctx.arc).toHaveBeenCalledWith(0, 0, 10, 0, Math.PI * 2);
    expect(ctx.stroke).toHaveBeenCalledTimes(1);
    expect(ctx.closePath).toHaveBeenCalledTimes(2);
  });

  it.each([['facetedGem', 2], ['fourPointStar', 1]] as const)('draws %s as a single ring holding %d figures', (shape, figures) => {
    const ctx = ctxMock();
    drawArcanePluginShape(as2d(ctx), shape, 0, 0, 10);
    expect(ctx.arc).toHaveBeenCalledTimes(1);
    expect(ctx.closePath).toHaveBeenCalledTimes(figures);
    for (const [x, y] of [...ctx.moveTo.mock.calls, ...ctx.lineTo.mock.calls]) {
      expect(Math.hypot(x, y)).toBeLessThanOrEqual(10 + 1e-9);
    }
  });

  it('picks the plugin drawing by set', () => {
    const classic = ctxMock();
    drawPluginGlyph(as2d(classic), 'classic', 'doubleHex', 0, 0, 10);
    expect(classic.arc).not.toHaveBeenCalled();
    const arcane = ctxMock();
    drawPluginGlyph(as2d(arcane), 'arcane', 'doubleHex', 0, 0, 10);
    expect(arcane.arc).toHaveBeenCalled();
  });

  it('picks the drawing by set', () => {
    const classic = ctxMock();
    drawGlyphShape(as2d(classic), 'classic', 'triangle', 0, 0, 10);
    expect(classic.arc).not.toHaveBeenCalled();
    const arcane = ctxMock();
    drawGlyphShape(as2d(arcane), 'arcane', 'triangle', 0, 0, 10);
    expect(arcane.arc).toHaveBeenCalled();
  });

  it('gives an orb one symbol for its whole hop', () => {
    expect(orbSymbol(3, 4)).toBe(orbSymbol(3, 4));
    expect(new Set([0, 1, 2, 3].map((i) => orbSymbol(i, 0)))).toEqual(new Set(ORB_SYMBOLS));
  });

  it('paints a classic orb as a filled dot', () => {
    const ctx = ctxMock();
    paintOrbCore(as2d(ctx), 'classic', 'star', 5, 5, 4, COLOUR);
    expect(ctx.arc).toHaveBeenCalledWith(5, 5, 4, 0, Math.PI * 2);
    expect(ctx.fillStyle).toBe(COLOUR);
    expect(ctx.fill).toHaveBeenCalledTimes(1);
  });

  it.each([['star', 8], ['diamond', 4], ['triangle', 3]] as const)('paints an arcane %s as a filled shape of %i points', (symbol, points) => {
    const ctx = ctxMock();
    paintOrbCore(as2d(ctx), 'arcane', symbol, 0, 0, 4, COLOUR);
    expect(ctx.moveTo.mock.calls.length + ctx.lineTo.mock.calls.length).toBe(points);
    expect(ctx.fill).toHaveBeenCalledTimes(1);
    expect(ctx.arc).not.toHaveBeenCalled();
  });

  it('paints an arcane cross as two strokes', () => {
    const ctx = ctxMock();
    paintOrbCore(as2d(ctx), 'arcane', 'cross', 0, 0, 4, COLOUR);
    expect(ctx.lineTo).toHaveBeenCalledTimes(2);
    expect(ctx.strokeStyle).toBe(COLOUR);
    expect(ctx.stroke).toHaveBeenCalledTimes(1);
    expect(ctx.fill).not.toHaveBeenCalled();
  });
});
