import { act, cleanup, render } from '@testing-library/react';
import { createElement } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  ARCANE_POINTS,
  arcaneStarStep,
  drawArcanePluginShape,
  drawPluginGlyph,
  drawArcaneShape,
  drawGlyphShape,
  ORB_SYMBOLS,
  orbSymbol,
  paintOrbCore,
  ambientConnections,
  BackgroundAnimation,
  chooseSplitConnections,
  collectGlyphConnections,
  type ConnectionGlyph,
  connectedGlyphId,
  continuationConnectionsForGlyph,
  DEFAULT_ANIM_ACCENT,
  DEFAULT_ANIM_BASE,
  DEFAULT_LAYERS,
  diamondPoints,
  dist,
  distSq,
  drawPluginShape,
  drawShape,
  facetedGemSegments,
  fourPointStarPoints,
  glyphShapePoints,
  isVisibleForConnection,
  limitedTrail,
  linkLineWidth,
  moteAttraction,
  nearestChainLightningTargets,
  pick,
  PLUGIN_COLOUR_MAP,
  PLUGIN_OPACITY_RANGE,
  PLUGIN_SHAPE_MAP,
  PLUGIN_SIZE_RANGE,
  pluginGlyphConnections,
  pluginHexagonRings,
  rand,
  regularPolygonPoints,
  SHAPES,
  splitConnectionsForGlyph,
  traceClosedPath,
  traceSegments,
  wrappedCoordinate,
} from './BackgroundAnimation';

function withMockedRandom<T>(value: number, assertion: () => T): T {
  const randomSpy = vi.spyOn(Math, 'random').mockReturnValue(value);
  try {
    return assertion();
  } finally {
    randomSpy.mockRestore();
  }
}


describe('animation constants', () => {
  it('enables every animation layer by default', () => {
    expect(DEFAULT_LAYERS).toEqual({
      glyphs: true,
      connections: true,
      dustMotes: true,
      orbs: true,
      constellationFlare: true,
      glyphIgnition: true,
      chainLightning: true,
      phaseShift: true,
      soulSplit: true,
      pluginGlyphs: true,
    });
  });

  it('keeps the default Tokyo Night base and accent palettes stable', () => {
    expect(DEFAULT_ANIM_BASE).toEqual([
      [125, 207, 255],
      [122, 162, 247],
      [187, 154, 247],
    ]);
    expect(DEFAULT_ANIM_ACCENT).toEqual([
      [247, 118, 142],
      [255, 158, 100],
      [224, 175, 104],
    ]);
  });

  it('keeps the ambient glyph shape catalogue stable', () => {
    expect(SHAPES).toEqual(['circle', 'triangle', 'diamond', 'pentagon', 'hexagon']);
  });

  it('maps installed plugin types to stable sigil defaults', () => {
    expect(PLUGIN_SHAPE_MAP).toEqual({
      rune: 'doubleHex',
      aspect: 'facetedGem',
    });
    expect(PLUGIN_COLOUR_MAP).toEqual({
      rune: [224, 175, 104],
      aspect: [187, 154, 247],
    });
    expect(PLUGIN_SIZE_RANGE).toEqual({
      rune: [24, 32],
      aspect: [24, 32],
    });
    expect(PLUGIN_OPACITY_RANGE).toEqual({
      rune: [0.35, 0.5],
      aspect: [0.35, 0.5],
    });
  });
});

describe('rand', () => {
  it.each([
    { random: 0, min: 10, max: 20, expected: 10 },
    { random: 0.25, min: -10, max: 10, expected: -5 },
    { random: 0.5, min: 10, max: 20, expected: 15 },
    { random: 0.999, min: 10, max: 20, expected: 19.990000000000002 },
    { random: 0.5, min: 7, max: 7, expected: 7 },
  ])('interpolates $random inside [$min, $max)', ({ random, min, max, expected }) => {
    withMockedRandom(random, () => {
      expect(rand(min, max)).toBeCloseTo(expected, 12);
    });
  });
});

describe('pick', () => {
  it.each([
    { random: 0, expected: 'first' },
    { random: 0.24, expected: 'first' },
    { random: 0.25, expected: 'second' },
    { random: 0.5, expected: 'third' },
    { random: 0.999, expected: 'fourth' },
  ])('selects $expected when Math.random returns $random', ({ random, expected }) => {
    withMockedRandom(random, () => {
      expect(pick(['first', 'second', 'third', 'fourth'])).toBe(expected);
    });
  });

  it('throws for an empty array', () => {
    withMockedRandom(0.5, () => {
      expect(() => pick([] as string[])).toThrow('pick() requires a non-empty array');
    });
  });
});

describe('dist', () => {
  it.each([
    { a: { x: 0, y: 0 }, b: { x: 3, y: 4 }, expected: 5 },
    { a: { x: 3, y: 4 }, b: { x: 0, y: 0 }, expected: 5 },
    { a: { x: -2, y: -3 }, b: { x: 1, y: 1 }, expected: 5 },
    { a: { x: 10.5, y: 20.25 }, b: { x: 10.5, y: 20.25 }, expected: 0 },
  ])('calculates Euclidean distance for %#', ({ a, b, expected }) => {
    expect(dist(a, b)).toBeCloseTo(expected, 12);
  });
});

describe('distSq', () => {
  it.each([
    { a: { x: 0, y: 0 }, b: { x: 3, y: 4 }, expected: 25 },
    { a: { x: 3, y: 4 }, b: { x: 0, y: 0 }, expected: 25 },
    { a: { x: -2, y: -3 }, b: { x: 1, y: 1 }, expected: 25 },
    { a: { x: 10.5, y: 20.25 }, b: { x: 10.5, y: 20.25 }, expected: 0 },
  ])('returns the squared distance for %#', ({ a, b, expected }) => {
    expect(distSq(a, b)).toBeCloseTo(expected, 12);
  });

  it('is the exact square of dist', () => {
    const a = { x: 1.25, y: -6.5 };
    const b = { x: -4.75, y: 3.5 };
    expect(distSq(a, b)).toBeCloseTo(dist(a, b) ** 2, 9);
  });
});

function canvasContextMock() {
  const gradient = { addColorStop: vi.fn() };
  return {
    arc: vi.fn(),
    beginPath: vi.fn(),
    clearRect: vi.fn(),
    closePath: vi.fn(),
    createRadialGradient: vi.fn(() => gradient),
    fill: vi.fn(),
    fillRect: vi.fn(),
    lineTo: vi.fn(),
    moveTo: vi.fn(),
    setTransform: vi.fn(),
    stroke: vi.fn(),
    fillStyle: '',
    globalAlpha: 1,
    lineCap: '',
    lineJoin: '',
    lineWidth: 0,
    shadowBlur: 0,
    shadowColor: '',
    strokeStyle: '',
  } as unknown as CanvasRenderingContext2D;
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('linkLineWidth', () => {
  it('uses the widest stroke when both endpoints are plugins', () => {
    expect(linkLineWidth(true, false)).toBe(2.8);
  });

  it('uses the medium stroke for a single plugin endpoint', () => {
    expect(linkLineWidth(false, true)).toBe(2.2);
  });

  it('uses the base stroke otherwise', () => {
    expect(linkLineWidth(false, false)).toBe(1.6);
  });
});

describe('chooseSplitConnections', () => {
  it('returns the first two connections when at least two exist', () => {
    expect(chooseSplitConnections([1, 2, 3])).toEqual([1, 2]);
  });

  it('returns the single connection when only one exists', () => {
    expect(chooseSplitConnections([7])).toEqual([7]);
  });

  it('returns an empty array when none exist', () => {
    expect(chooseSplitConnections<number>([])).toEqual([]);
  });
});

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

  describe('connection helpers', () => {
    const glyphs = [
      { id: 1, x: 0, y: 0, opacity: 0.5 },
      { id: 2, x: 3, y: 4, opacity: 0.5 },
      { id: 3, x: 100, y: 0, opacity: 0 },
    ];
    const pluginGlyphs = [
      { glyphId: 10, x: 0, y: 10, opacity: 0.5 },
      { glyphId: 11, x: 0, y: 20, opacity: 0.5 },
      { glyphId: 12, x: 500, y: 500, opacity: 0 },
    ];

    it.each([
      [{ opacity: 0.01 }, false],
      [{ opacity: 0.011 }, true],
    ])('checks connection visibility for %#', (item, expected) => {
      expect(isVisibleForConnection(item)).toBe(expected);
    });

    it('finds visible ambient glyph connections within the threshold', () => {
      expect(ambientConnections(glyphs, 10)).toEqual([[1, 2, 5]]);
    });

    it('finds plugin-to-ambient and plugin-to-plugin connections in draw order', () => {
      expect(pluginGlyphConnections(glyphs, pluginGlyphs, 10)).toEqual([
        [10, 1, 10],
        [10, 2, Math.sqrt(45)],
        [10, 11, 10],
      ]);
    });

    it('combines ambient and plugin connections only when plugin glyphs are enabled', () => {
      expect(collectGlyphConnections(glyphs, pluginGlyphs, false)).toEqual([[1, 2, 5]]);
      expect(collectGlyphConnections(glyphs, pluginGlyphs, true)).toHaveLength(6);
    });

    describe('distance predicate on the connection hot path', () => {
      // Every fixture below is fully visible (opacity 1) so separation is the
      // only variable: these cases fail if the squared-distance rejection is
      // removed, and the exactly-at-threshold cases fail if `<` becomes `<=`.
      const AMBIENT_MAX = 100;
      const PLUGIN_TO_AMBIENT_MAX = AMBIENT_MAX * 1.3;
      const PLUGIN_TO_PLUGIN_MAX = PLUGIN_TO_AMBIENT_MAX * 1.5;

      const visibleAmbientPair = (separation: number): ConnectionGlyph[] => [
        { id: 1, x: 0, y: 0, opacity: 1 },
        { id: 2, x: separation, y: 0, opacity: 1 },
      ];

      it.each([
        { label: 'just inside', separation: AMBIENT_MAX - 1, connects: true },
        { label: 'exactly at', separation: AMBIENT_MAX, connects: false },
        { label: 'just outside', separation: AMBIENT_MAX + 1, connects: false },
      ])('ambient glyphs $label the threshold connect: $connects', ({ separation, connects }) => {
        const conns = ambientConnections(visibleAmbientPair(separation), AMBIENT_MAX);

        expect(conns).toHaveLength(connects ? 1 : 0);
        if (connects) {
          expect(conns[0][0]).toBe(1);
          expect(conns[0][1]).toBe(2);
          expect(conns[0][2]).toBeCloseTo(separation, 12);
        }
      });

      it('stores the Euclidean distance rather than the squared distance', () => {
        const conns = ambientConnections(
          [
            { id: 1, x: 0, y: 0, opacity: 1 },
            { id: 2, x: 30, y: 40, opacity: 1 },
          ],
          AMBIENT_MAX,
        );

        expect(conns).toHaveLength(1);
        expect(conns[0][2]).toBeCloseTo(50, 12);
      });

      it.each([
        { label: 'just inside', separation: PLUGIN_TO_AMBIENT_MAX - 1, connects: true },
        { label: 'exactly at', separation: PLUGIN_TO_AMBIENT_MAX, connects: false },
        { label: 'just outside', separation: PLUGIN_TO_AMBIENT_MAX + 1, connects: false },
      ])('plugin-to-ambient pairs $label the threshold connect: $connects', ({ separation, connects }) => {
        const conns = pluginGlyphConnections(
          [{ id: 1, x: separation, y: 0, opacity: 1 }],
          [{ glyphId: 10, x: 0, y: 0, opacity: 1 }],
          AMBIENT_MAX,
        );

        expect(conns).toHaveLength(connects ? 1 : 0);
        if (connects) {
          expect(conns[0][0]).toBe(10);
          expect(conns[0][1]).toBe(1);
          expect(conns[0][2]).toBeCloseTo(separation, 12);
        }
      });

      it.each([
        { label: 'just inside', separation: PLUGIN_TO_PLUGIN_MAX - 1, connects: true },
        { label: 'exactly at', separation: PLUGIN_TO_PLUGIN_MAX, connects: false },
        { label: 'just outside', separation: PLUGIN_TO_PLUGIN_MAX + 1, connects: false },
      ])('plugin-to-plugin pairs $label the threshold connect: $connects', ({ separation, connects }) => {
        const conns = pluginGlyphConnections(
          [],
          [
            { glyphId: 10, x: 0, y: 0, opacity: 1 },
            { glyphId: 11, x: separation, y: 0, opacity: 1 },
          ],
          AMBIENT_MAX,
        );

        expect(conns).toHaveLength(connects ? 1 : 0);
        if (connects) {
          expect(conns[0][0]).toBe(10);
          expect(conns[0][1]).toBe(11);
          expect(conns[0][2]).toBeCloseTo(separation, 12);
        }
      });

      it.each([0, -1])('rejects every pair for a non-positive threshold of %i', (maxDistance) => {
        expect(ambientConnections(visibleAmbientPair(1), maxDistance)).toEqual([]);
        expect(
          pluginGlyphConnections(
            [{ id: 1, x: 0, y: 0, opacity: 1 }],
            [
              { glyphId: 10, x: 0, y: 0, opacity: 1 },
              { glyphId: 11, x: 1, y: 0, opacity: 1 },
            ],
            maxDistance,
          ),
        ).toEqual([]);
      });
    });

    it('filters split and continuation connections around a glyph', () => {
      const connections: [number, number, number][] = [[1, 2, 5], [2, 3, 6], [3, 4, 7]];

      expect(splitConnectionsForGlyph(connections, 2)).toEqual([[1, 2, 5], [2, 3, 6]]);
      expect(continuationConnectionsForGlyph(connections, 2, 1)).toEqual([[2, 3, 6]]);
      expect(connectedGlyphId([2, 3, 6], 2)).toBe(3);
    });
  });

  describe('mote helpers', () => {
    it.each([
      [{ x: 0, y: 0 }, { x: 10, y: 0, opacity: 0.5 }, 80, 0.02, { ax: 0.0175, ay: 0 }],
      [{ x: 0, y: 0 }, { x: 80, y: 0, opacity: 0.5 }, 80, 0.02, { ax: 0, ay: 0 }],
      [{ x: 0, y: 0 }, { x: 10, y: 0, opacity: 0.03 }, 80, 0.02, { ax: 0, ay: 0 }],
      [{ x: 1, y: 1 }, { x: 1, y: 1, opacity: 0.5 }, 80, 0.02, { ax: 0, ay: 0 }],
    ])('calculates attraction force for %#', (mote, target, range, strength, expected) => {
      expect(moteAttraction(mote, target, range, strength).ax).toBeCloseTo(expected.ax);
      expect(moteAttraction(mote, target, range, strength).ay).toBeCloseTo(expected.ay);
    });

    it.each([
      [-11, 100, 10, 110],
      [111, 100, 10, -10],
      [50, 100, 10, 50],
    ])('wraps coordinates around the canvas edge', (value, size, margin, expected) => {
      expect(wrappedCoordinate(value, size, margin)).toBe(expected);
    });

    it('keeps only the newest trail points', () => {
      const trail = [{ x: 0, y: 0 }, { x: 1, y: 1 }];

      expect(limitedTrail(trail, { x: 2, y: 2 }, 2)).toEqual([{ x: 1, y: 1 }, { x: 2, y: 2 }]);
    });
  });

  describe('chain lightning target helper', () => {
    it('returns the nearest eligible targets, capped at three', () => {
      const dest = { id: 1, x: 0, y: 0 };
      const glyphs = [
        dest,
        { id: 2, x: 5, y: 0 },
        { id: 3, x: 11, y: 0 },
        { id: 4, x: 20, y: 0 },
        { id: 5, x: 30, y: 0 },
        { id: 6, x: 40, y: 0 },
      ];

      expect(nearestChainLightningTargets(glyphs, dest, 35).map(g => g.id)).toEqual([3, 4, 5]);
    });

    describe('BackgroundAnimation render loop', () => {
      let rafCallbacks: FrameRequestCallback[];

      beforeEach(() => {
        rafCallbacks = [];
        vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(canvasContextMock());
        vi.spyOn(globalThis, 'requestAnimationFrame').mockImplementation((callback) => {
          rafCallbacks.push(callback);
          return rafCallbacks.length;
        });
        vi.spyOn(globalThis, 'cancelAnimationFrame').mockImplementation(() => undefined);
        Object.defineProperty(globalThis, 'innerWidth', { configurable: true, value: 800 });
        Object.defineProperty(globalThis, 'innerHeight', { configurable: true, value: 600 });
        Object.defineProperty(globalThis, 'devicePixelRatio', { configurable: true, value: 1 });
        Object.defineProperty(globalThis, 'matchMedia', {
          configurable: true,
          value: vi.fn(() => ({ matches: false })),
        });
      });

      it('initializes canvas animation state and renders a frame', () => {
        render(
          createElement(BackgroundAnimation, {
            plugins: [
              { name: 'Docs', type: 'rune', shortDescription: 'Documentation helper' },
              { name: 'Security', type: 'aspect', shortDescription: 'Security helper' },
            ] as never,
          }),
        );

        act(() => {
          rafCallbacks.shift()?.(50);
          for (let frame = 1; frame <= 700; frame++) {
            rafCallbacks.shift()?.(50 + frame * 50);
          }
        });

        const ctx = vi.mocked(HTMLCanvasElement.prototype.getContext).mock.results[0].value as CanvasRenderingContext2D;
        expect(ctx.clearRect).toHaveBeenCalled();
        expect(ctx.beginPath).toHaveBeenCalled();
        expect(globalThis.requestAnimationFrame).toHaveBeenCalled();
        // Drives 700 synchronous frames through a jsdom canvas mock: ~1.5s on a
        // developer machine, but this is the single slowest test in the suite and
        // it degrades with worker contention, not with anything it asserts. A
        // loaded CI runner has been observed at 17s, which overran the previous
        // 15s deadline and failed the build on timing alone. The budget is
        // therefore set well clear of the worst observed run rather than just
        // above it; a real regression here fails on the assertions, not the clock.
      }, 60000);

      it('stops scheduling frames while the tab is hidden and resumes when shown', () => {
        const { unmount } = render(createElement(BackgroundAnimation));
        const rafMock = vi.mocked(globalThis.requestAnimationFrame);
        const cancelMock = vi.mocked(globalThis.cancelAnimationFrame);
        const setHidden = (hidden: boolean) => {
          Object.defineProperty(document, 'hidden', { configurable: true, value: hidden });
          document.dispatchEvent(new Event('visibilitychange'));
        };

        try {
          const scheduledBeforeHide = rafMock.mock.calls.length;
          expect(scheduledBeforeHide).toBe(1);

          setHidden(true);
          expect(cancelMock).toHaveBeenCalledTimes(1);

          setHidden(false);
          expect(rafMock).toHaveBeenCalledTimes(scheduledBeforeHide + 1);
        } finally {
          Reflect.deleteProperty(document, 'hidden');
          unmount();
        }
      });

      it('does not animate when reduced motion is requested', () => {
        Object.defineProperty(globalThis, 'matchMedia', {
          configurable: true,
          value: vi.fn(() => ({ matches: true })),
        });

        render(createElement(BackgroundAnimation));

        expect(globalThis.requestAnimationFrame).not.toHaveBeenCalled();
      });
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
