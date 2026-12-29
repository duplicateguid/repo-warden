import { describe, expect, it } from 'vitest';

import { type ConnectionGlyph, ambientConnections, chooseSplitConnections, collectGlyphConnections, connectedGlyphId, continuationConnectionsForGlyph, isVisibleForConnection, linkLineWidth, nearestChainLightningTargets, pluginGlyphConnections, splitConnectionsForGlyph } from './connections';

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
});
