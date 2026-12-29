import { canvasContextMock } from './canvasFixture';
import { createScene, indexGlyphs, type AnimationSettings, type Scene } from './scene';
import { DEFAULT_ANIM_ACCENT, DEFAULT_ANIM_BASE, DEFAULT_LAYERS, type Glyph, type PluginGlyph } from './types';

export function glyphFixture(over: Partial<Glyph> = {}): Glyph {
  return {
    id: 10_000, x: 100, y: 100, vx: 0, vy: 0, shape: 'circle', color: [1, 2, 3], size: 10, phase: 0,
    opacity: 0.5, targetOpacity: 0.5, flash: 0, ignitionScale: 1, alive: true, age: 0, lifespan: 1000, ...over,
  };
}

export function pluginGlyphFixture(over: Partial<PluginGlyph> = {}): PluginGlyph {
  return {
    key: 'rune:docs', pluginName: 'Docs', pluginType: 'rune', shortDescription: 'Documentation helper', shape: 'doubleHex',
    color: [4, 5, 6], x: 200, y: 100, targetX: 200, targetY: 100, vx: 0, vy: 0, size: 28, phase: 0,
    opacity: 0.4, targetOpacity: 0.4, flash: 0, ignitionScale: 1, glyphId: 0, ...over,
  };
}

/** A scene of 800 by 600 with a recording context, its glyphs already indexed. */
export function sceneFixture(over: Partial<Scene> = {}, settings: Partial<AnimationSettings> = {}): Scene {
  const current: AnimationSettings = {
    layers: DEFAULT_LAYERS, animBase: DEFAULT_ANIM_BASE, animAccent: DEFAULT_ANIM_ACCENT,
    lightMode: false, glyphSet: 'classic', plugins: [], ...settings,
  };
  const scene: Scene = { ...createScene(canvasContextMock(), { current }), w: 800, h: 600, ...over };
  indexGlyphs(scene);
  return scene;
}
