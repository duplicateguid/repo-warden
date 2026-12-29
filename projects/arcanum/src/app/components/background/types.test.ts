import { describe, expect, it } from 'vitest';

import { PLUGIN_COLOUR_MAP, PLUGIN_OPACITY_RANGE, PLUGIN_SHAPE_MAP, PLUGIN_SIZE_RANGE } from './pluginShapes';
import { SHAPES } from './shapes';
import { DEFAULT_ANIM_ACCENT, DEFAULT_ANIM_BASE, DEFAULT_LAYERS } from './types';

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
