import type { InstalledPlugin } from '../../api/client';
import type { GlyphSet } from './shapes';
import type { AnimationLayers, BurstParticle, DustMote, Glyph, LightningArc, Orb, PluginGlyph, RGB, Ripple, SoulTendril } from './types';

/** What the user and the theme choose. The component replaces it whole when a prop changes. */
export interface AnimationSettings {
  layers: AnimationLayers;
  animBase: RGB[];
  animAccent: RGB[];
  lightMode: boolean;
  glyphSet: GlyphSet;
  plugins: InstalledPlugin[];
}

/** Everything one running animation knows; each module updates and draws its own part. */
export interface Scene {
  ctx: CanvasRenderingContext2D;
  /** Read each frame, so a change shows without restarting the animation. */
  settings: { readonly current: AnimationSettings };
  w: number;
  h: number;
  glyphs: Glyph[];
  pGlyphs: PluginGlyph[];
  /** Glyphs by id. `indexGlyphs` refreshes both maps whenever the lists have changed. */
  glyphIndex: Map<number, Glyph>;
  pluginIndex: Map<number, PluginGlyph>;
  motes: DustMote[];
  orbs: Orb[];
  bursts: BurstParticle[];
  ripples: Ripple[];
  lightningArcs: LightningArc[];
  soulTendrils: SoulTendril[];
  lastTime: number;
  frame: number;
  nextGlyphId: number;
  nextPluginGlyphId: number;
}

export function createScene(ctx: CanvasRenderingContext2D, settings: Scene['settings']): Scene {
  return {
    ctx,
    settings,
    w: 0,
    h: 0,
    glyphs: [],
    pGlyphs: [],
    glyphIndex: new Map(),
    pluginIndex: new Map(),
    motes: [],
    orbs: [],
    bursts: [],
    ripples: [],
    lightningArcs: [],
    soulTendrils: [],
    lastTime: 0,
    frame: 0,
    nextGlyphId: 10_000, // start high so plugin glyph IDs (0–999) don't collide
    nextPluginGlyphId: 0,
  };
}

/**
 * Refresh the id maps. Drawing looks both ends of every connection up on every
 * frame, which is too often to search the lists.
 */
export function indexGlyphs(s: Scene) {
  s.glyphIndex.clear();
  for (const g of s.glyphs) s.glyphIndex.set(g.id, g);
  s.pluginIndex.clear();
  for (const pg of s.pGlyphs) s.pluginIndex.set(pg.glyphId, pg);
}

export function glyphById(s: Scene, id: number): Glyph | undefined { return s.glyphIndex.get(id); }
export function pluginGlyphById(s: Scene, id: number): PluginGlyph | undefined { return s.pluginIndex.get(id); }
export function anyGlyphById(s: Scene, id: number): Glyph | PluginGlyph | undefined {
  return glyphById(s, id) ?? pluginGlyphById(s, id);
}

// Light themes need higher opacity for elements to be visible on bright backgrounds.
export function oBoost(s: Scene, v: number): number { return s.settings.current.lightMode ? Math.min(v * 3.5, 1) : v; }
