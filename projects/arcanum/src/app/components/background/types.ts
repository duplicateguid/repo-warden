import type { InstalledPluginType } from '../../api/client';
import type { PluginShapeType } from './pluginShapes';
import type { GlyphShape } from './shapes';

export type RGB = [number, number, number];

export interface AnimationLayers {
  glyphs: boolean;
  connections: boolean;
  dustMotes: boolean;
  orbs: boolean;
  constellationFlare: boolean;
  glyphIgnition: boolean;
  chainLightning: boolean;
  phaseShift: boolean;
  soulSplit: boolean;
  pluginGlyphs: boolean;
}

export const DEFAULT_LAYERS: AnimationLayers = {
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
};

// ── Default animation palettes (Tokyo Night) ──────────────────────────────

export const DEFAULT_ANIM_BASE: RGB[] = [
  [125, 207, 255], // #7dcfff cyan
  [122, 162, 247], // #7aa2f7 periwinkle
  [187, 154, 247], // #bb9af7 purple
];

export const DEFAULT_ANIM_ACCENT: RGB[] = [
  [247, 118, 142], // #f7768e coral
  [255, 158, 100], // #ff9e64 amber
  [224, 175, 104], // #e0af68 gold
];

// ── Interfaces ────────────────────────────────────────────────────────────

export interface PluginGlyph {
  key: string;                 // unique key: "type:name"
  pluginName: string;
  pluginType: InstalledPluginType;
  shortDescription: string;
  shape: PluginShapeType;
  color: RGB;
  x: number; y: number;
  targetX: number; targetY: number;
  vx: number; vy: number;
  size: number;
  phase: number;
  opacity: number;
  targetOpacity: number;
  flash: number;
  ignitionScale: number;
  glyphId: number;             // stable id for orb/connection routing
}

export interface Glyph {
  id: number;           // stable identity (survives array re-indexing)
  x: number; y: number;
  vx: number; vy: number;
  shape: GlyphShape;
  color: RGB;
  size: number;
  phase: number;        // for pulse animation
  opacity: number;
  targetOpacity: number;
  flash: number;        // brightness flash from orb arrival, decays to 0
  ignitionScale: number; // temporary scale-up for ignition effect, decays to 1
  alive: boolean;
  age: number;
  lifespan: number;     // frames before fade-out begins
}

export interface DustMote {
  x: number; y: number;
  vx: number; vy: number;
  trail: { x: number; y: number }[];
  color: RGB;
  opacity: number;
}

export interface Orb {
  fromGlyph: number;   // glyph id (stable)
  toGlyph: number;     // glyph id (stable)
  t: number;           // 0→1 progress along connection
  speed: number;
  color: RGB;
  size: number;        // 1.0 = normal, <1 = split child
}

export interface BurstParticle {
  x: number; y: number;
  vx: number; vy: number;
  color: RGB;
  life: number;
  maxLife: number;
}

export interface Ripple {
  x: number; y: number;
  color: RGB;
  radius: number;
  maxRadius: number;
  life: number;
  maxLife: number;
}

export interface LightningArc {
  segments: { x: number; y: number }[];
  color: RGB;
  life: number;
  maxLife: number;
}

export interface SoulTendril {
  points: { x: number; y: number }[];
  cx: number; cy: number;
  angle: number;
  curvature: number;
  color: RGB;
  life: number;
  maxLife: number;
  speed: number;
}

export type ArrivalEffect = 'constellationFlare' | 'glyphIgnition' | 'chainLightning' | 'phaseShift' | 'soulSplit';
export const EFFECTS: ArrivalEffect[] = ['constellationFlare', 'glyphIgnition', 'chainLightning', 'phaseShift', 'soulSplit'];
