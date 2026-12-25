import { useEffect, useRef, useState } from 'react';
import { runWhileActive } from '../lib/animationLoop';
import type { InstalledPlugin, InstalledPluginType } from '../api/client';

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

export function rand(min: number, max: number) {
  return Math.random() * (max - min) + min;
}
export function pick<T>(arr: T[]): T {
  if (arr.length === 0) {
    throw new Error('pick() requires a non-empty array');
  }
  return arr[Math.floor(Math.random() * arr.length)];
}
export function linkLineWidth(bothPlugin: boolean, isPlugin: boolean): number {
  if (bothPlugin) return 2.8;
  if (isPlugin) return 2.2;
  return 1.6;
}
export function chooseSplitConnections<T>(conns: T[]): T[] {
  if (conns.length >= 2) return [conns[0], conns[1]];
  if (conns.length === 1) return [conns[0]];
  return [];
}
export function dist(a: { x: number; y: number }, b: { x: number; y: number }) {
  return Math.hypot(a.x - b.x, a.y - b.y);
}

// distSq returns the squared distance between two points. It avoids the sqrt in
// dist(), so it is used as a cheap early-reject in the O(n^2)-per-frame
// connection loops: only pairs whose squared distance is under the (squared)
// threshold pay for the full dist() call.
export function distSq(a: { x: number; y: number }, b: { x: number; y: number }) {
  const dx = a.x - b.x;
  const dy = a.y - b.y;
  return dx * dx + dy * dy;
}

// ── Glyph shapes ──────────────────────────────────────────────────────────

export interface Point {
  x: number;
  y: number;
}

export type Connection = [number, number, number];
export type GlyphShape = 'circle' | 'triangle' | 'diamond' | 'pentagon' | 'hexagon';
export const SHAPES: GlyphShape[] = ['circle', 'triangle', 'diamond', 'pentagon', 'hexagon'];

export function regularPolygonPoints(x: number, y: number, r: number, sides: number, angleOffset = 0): Point[] {
  return Array.from({ length: sides }, (_, i) => {
    const a = (i / sides) * Math.PI * 2 + angleOffset;
    return { x: x + Math.cos(a) * r, y: y + Math.sin(a) * r };
  });
}

export function diamondPoints(x: number, y: number, r: number, widthRatio = 0.7): Point[] {
  return [
    { x, y: y - r },
    { x: x + r * widthRatio, y },
    { x, y: y + r },
    { x: x - r * widthRatio, y },
  ];
}

export function glyphShapePoints(shape: GlyphShape, x: number, y: number, r: number): Point[] {
  switch (shape) {
    case 'circle':
      return [];
    case 'triangle':
      return regularPolygonPoints(x, y, r, 3, -Math.PI / 2);
    case 'diamond':
      return diamondPoints(x, y, r);
    case 'pentagon':
      return regularPolygonPoints(x, y, r, 5, -Math.PI / 2);
    case 'hexagon':
      return regularPolygonPoints(x, y, r, 6);
  }
}

export function traceClosedPath(ctx: CanvasRenderingContext2D, points: Point[]) {
  if (points.length === 0) return;
  ctx.moveTo(points[0].x, points[0].y);
  for (let i = 1; i < points.length; i++) {
    ctx.lineTo(points[i].x, points[i].y);
  }
  ctx.closePath();
}

export function drawShape(ctx: CanvasRenderingContext2D, shape: GlyphShape, x: number, y: number, r: number) {
  ctx.beginPath();
  if (shape === 'circle') {
    ctx.arc(x, y, r, 0, Math.PI * 2);
    return;
  }
  traceClosedPath(ctx, glyphShapePoints(shape, x, y, r));
}

// ── Glyph sets ──────────────────────────────────────────────────────────────

/** `classic` draws plain outlines and round orbs; `arcane` draws ringed sigils and small symbols. */
export type GlyphSet = 'classic' | 'arcane';

/** How many points each arcane sigil has, by the classic shape it replaces. */
export const ARCANE_POINTS: Record<GlyphShape, number> = {
  circle: 7,
  triangle: 3,
  diamond: 4,
  pentagon: 5,
  hexagon: 6,
};

/** Share of the ring's radius at which a sigil's points sit. */
const ARCANE_INSET = 0.82;
const ARCANE_CORE = 0.25;
/** A sigil has more strokes than a classic glyph, so each is drawn finer. */
export const ARCANE_LINE_WIDTH = 1.2;
export const CLASSIC_LINE_WIDTH = 1.8;
/** Plugin seals are larger than ambient sigils, so they carry a slightly heavier line. */
export const ARCANE_PLUGIN_LINE_WIDTH = 1.6;

/** How far round the ring each chord of a star sigil jumps. */
export function arcaneStarStep(points: number): number {
  return points >= 7 ? 3 : 2;
}

/**
 * Trace an arcane sigil as one path: a ring of radius r, the same size as the
 * classic shape it stands in for, holding a star (five points or more) or a
 * polygon with a small core (three or four).
 */
export function drawArcaneShape(ctx: CanvasRenderingContext2D, shape: GlyphShape, x: number, y: number, r: number) {
  const n = ARCANE_POINTS[shape];
  const pts = regularPolygonPoints(x, y, r * ARCANE_INSET, n, -Math.PI / 2);
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arc(x, y, r, 0, Math.PI * 2);
  if (n < 5) {
    traceClosedPath(ctx, pts);
    ctx.moveTo(x + r * ARCANE_CORE, y);
    ctx.arc(x, y, r * ARCANE_CORE, 0, Math.PI * 2);
    return;
  }
  const step = arcaneStarStep(n);
  for (let i = 0; i < n; i++) {
    const to = pts[(i + step) % n];
    ctx.moveTo(pts[i].x, pts[i].y);
    ctx.lineTo(to.x, to.y);
  }
}

/** Trace a glyph in the given set. The caller strokes (and may fill) the path. */
export function drawGlyphShape(ctx: CanvasRenderingContext2D, set: GlyphSet, shape: GlyphShape, x: number, y: number, r: number) {
  if (set === 'arcane') drawArcaneShape(ctx, shape, x, y, r);
  else drawShape(ctx, shape, x, y, r);
}

/** The simple symbols that travel between glyphs in the arcane set. */
export type OrbSymbol = 'star' | 'diamond' | 'cross' | 'triangle';
export const ORB_SYMBOLS: OrbSymbol[] = ['star', 'diamond', 'cross', 'triangle'];
/** An arcane symbol is drawn this much larger than the round orb, so its shape reads. */
const ORB_SYMBOL_SCALE = 1.7;

/** Which symbol an orb carries: fixed for the hop it is on. */
export function orbSymbol(fromGlyph: number, toGlyph: number): OrbSymbol {
  return ORB_SYMBOLS[Math.abs(fromGlyph + toGlyph) % ORB_SYMBOLS.length];
}

function orbSymbolPoints(symbol: OrbSymbol, x: number, y: number, r: number): Point[] {
  if (symbol === 'star') return fourPointStarPoints(x, y, r);
  if (symbol === 'diamond') return diamondPoints(x, y, r, 0.6);
  return regularPolygonPoints(x, y, r, 3, -Math.PI / 2);
}

/** Paint a travelling orb's core in `colour`: a dot in the classic set, a small symbol in the arcane one. */
export function paintOrbCore(ctx: CanvasRenderingContext2D, set: GlyphSet, symbol: OrbSymbol, x: number, y: number, radius: number, colour: string) {
  ctx.beginPath();
  if (set === 'classic') {
    ctx.arc(x, y, radius, 0, Math.PI * 2);
    ctx.fillStyle = colour;
    ctx.fill();
    return;
  }
  const r = radius * ORB_SYMBOL_SCALE;
  if (symbol === 'cross') {
    ctx.moveTo(x - r, y);
    ctx.lineTo(x + r, y);
    ctx.moveTo(x, y - r);
    ctx.lineTo(x, y + r);
    ctx.strokeStyle = colour;
    ctx.lineWidth = radius * 0.7;
    ctx.stroke();
    return;
  }
  traceClosedPath(ctx, orbSymbolPoints(symbol, x, y, r));
  ctx.fillStyle = colour;
  ctx.fill();
}

// ── Plugin glyph shapes ───────────────────────────────────────────────────

type PluginShapeType = 'doubleHex' | 'facetedGem' | 'fourPointStar';

export function fourPointStarPoints(x: number, y: number, r: number): Point[] {
  return Array.from({ length: 8 }, (_, i) => {
    const a = (i / 8) * Math.PI * 2 - Math.PI / 2;
    const rad = i % 2 === 0 ? r : r * 0.3;
    return { x: x + Math.cos(a) * rad, y: y + Math.sin(a) * rad };
  });
}

export function pluginHexagonRings(x: number, y: number, r: number): Point[][] {
  return [
    regularPolygonPoints(x, y, r, 6, -Math.PI / 6),
    regularPolygonPoints(x, y, r * 0.55, 6),
  ];
}

export function facetedGemSegments(x: number, y: number, r: number): [Point, Point][] {
  const w = r * 0.75;
  const h = r;
  return [
    [{ x: x - w * 0.5, y }, { x: x + w * 0.5, y }],
    [{ x, y: y - h }, { x: x - w * 0.3, y }],
    [{ x, y: y - h }, { x: x + w * 0.3, y }],
    [{ x, y: y + h }, { x: x - w * 0.3, y }],
    [{ x, y: y + h }, { x: x + w * 0.3, y }],
  ];
}

export function traceSegments(ctx: CanvasRenderingContext2D, segments: [Point, Point][]) {
  for (const [start, end] of segments) {
    ctx.moveTo(start.x, start.y);
    ctx.lineTo(end.x, end.y);
  }
}

export const PLUGIN_SHAPE_MAP: Record<InstalledPluginType, PluginShapeType> = {
  rune: 'doubleHex',
  aspect: 'facetedGem',
};

export const PLUGIN_COLOUR_MAP: Record<InstalledPluginType, RGB> = {
  rune:    [224, 175, 104], // #e0af68 gold
  aspect:  [187, 154, 247], // #bb9af7 purple
};

export const PLUGIN_SIZE_RANGE: Record<InstalledPluginType, [number, number]> = {
  rune:    [24, 32],
  aspect:  [24, 32],
};

export const PLUGIN_OPACITY_RANGE: Record<InstalledPluginType, [number, number]> = {
  rune:    [0.35, 0.5],
  aspect:  [0.35, 0.5],
};

export function drawPluginShape(ctx: CanvasRenderingContext2D, shape: PluginShapeType, x: number, y: number, r: number) {
  ctx.beginPath();
  switch (shape) {
    case 'doubleHex': {
      const [outer, inner] = pluginHexagonRings(x, y, r);
      traceClosedPath(ctx, outer);
      ctx.stroke();
      ctx.beginPath();
      traceClosedPath(ctx, inner);
      break;
    }
    case 'facetedGem': {
      traceClosedPath(ctx, diamondPoints(x, y, r, 0.75));
      ctx.stroke();
      ctx.beginPath();
      traceSegments(ctx, facetedGemSegments(x, y, r));
      break;
    }
    case 'fourPointStar': {
      traceClosedPath(ctx, fourPointStarPoints(x, y, r));
      break;
    }
  }
}

/** Share of a seal's radius taken by its inner ring and by the figure it holds. */
const SEAL_INNER_RING = 0.86;
const SEAL_FIGURE = 0.8;
const SEAL_STAR = 0.5;

function traceRing(ctx: CanvasRenderingContext2D, x: number, y: number, r: number) {
  ctx.moveTo(x + r, y);
  ctx.arc(x, y, r, 0, Math.PI * 2);
}

/**
 * Draw a plugin glyph as an arcane seal of the same radius as its classic
 * shape: a rune is a double ring holding a hexagram, an aspect a ring holding a
 * diamond and a four-point star. Like drawPluginShape, it strokes the outer
 * part itself and leaves the inner figure as the open path for the caller.
 */
export function drawArcanePluginShape(ctx: CanvasRenderingContext2D, shape: PluginShapeType, x: number, y: number, r: number) {
  ctx.beginPath();
  traceRing(ctx, x, y, r);
  if (shape === 'doubleHex') traceRing(ctx, x, y, r * SEAL_INNER_RING);
  ctx.stroke();
  ctx.beginPath();
  if (shape === 'doubleHex') {
    traceClosedPath(ctx, regularPolygonPoints(x, y, r * SEAL_FIGURE, 3, -Math.PI / 2));
    traceClosedPath(ctx, regularPolygonPoints(x, y, r * SEAL_FIGURE, 3, Math.PI / 2));
    return;
  }
  if (shape === 'facetedGem') traceClosedPath(ctx, diamondPoints(x, y, r * SEAL_FIGURE * 1.1, 0.75));
  traceClosedPath(ctx, fourPointStarPoints(x, y, r * (shape === 'facetedGem' ? SEAL_STAR : SEAL_FIGURE)));
}

/** Draw a plugin glyph in the given set. The caller strokes (and may fill) the open path. */
export function drawPluginGlyph(ctx: CanvasRenderingContext2D, set: GlyphSet, shape: PluginShapeType, x: number, y: number, r: number) {
  if (set === 'arcane') drawArcanePluginShape(ctx, shape, x, y, r);
  else drawPluginShape(ctx, shape, x, y, r);
}

// ── Interfaces ────────────────────────────────────────────────────────────

interface PluginGlyph {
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

interface Glyph {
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

interface DustMote {
  x: number; y: number;
  vx: number; vy: number;
  trail: { x: number; y: number }[];
  color: RGB;
  opacity: number;
}

export interface MoteForce {
  ax: number;
  ay: number;
}

interface Orb {
  fromGlyph: number;   // glyph id (stable)
  toGlyph: number;     // glyph id (stable)
  t: number;           // 0→1 progress along connection
  speed: number;
  color: RGB;
  size: number;        // 1.0 = normal, <1 = split child
}

interface BurstParticle {
  x: number; y: number;
  vx: number; vy: number;
  color: RGB;
  life: number;
  maxLife: number;
}

interface Ripple {
  x: number; y: number;
  color: RGB;
  radius: number;
  maxRadius: number;
  life: number;
  maxLife: number;
}

interface LightningArc {
  segments: { x: number; y: number }[];
  color: RGB;
  life: number;
  maxLife: number;
}

interface SoulTendril {
  points: { x: number; y: number }[];
  cx: number; cy: number;
  angle: number;
  curvature: number;
  color: RGB;
  life: number;
  maxLife: number;
  speed: number;
}

type ArrivalEffect = 'constellationFlare' | 'glyphIgnition' | 'chainLightning' | 'phaseShift' | 'soulSplit';
const EFFECTS: ArrivalEffect[] = ['constellationFlare', 'glyphIgnition', 'chainLightning', 'phaseShift', 'soulSplit'];

// ── Constants ─────────────────────────────────────────────────────────────

const CONNECTION_DIST = 400;
const GLYPH_COUNT = 35;
const MOTE_COUNT = 40;
const MAX_ORBS = 22;

const MAX_PLUGIN_GLYPHS = 20;

export interface ConnectionGlyph {
  id: number;
  x: number;
  y: number;
  opacity: number;
}

export interface ConnectionPluginGlyph {
  glyphId: number;
  x: number;
  y: number;
  opacity: number;
}

export function isVisibleForConnection(item: { opacity: number }): boolean {
  return item.opacity > 0.01;
}

export function ambientConnections(glyphs: ConnectionGlyph[], maxDistance = CONNECTION_DIST): Connection[] {
  // Squaring would turn a non-positive threshold positive; distances are never
  // below zero, so such a threshold must keep rejecting every pair.
  if (maxDistance <= 0) return [];
  const conns: Connection[] = [];
  const maxSq = maxDistance * maxDistance;
  for (let i = 0; i < glyphs.length; i++) {
    if (!isVisibleForConnection(glyphs[i])) continue;
    for (let j = i + 1; j < glyphs.length; j++) {
      if (!isVisibleForConnection(glyphs[j])) continue;
      if (distSq(glyphs[i], glyphs[j]) < maxSq) {
        conns.push([glyphs[i].id, glyphs[j].id, dist(glyphs[i], glyphs[j])]);
      }
    }
  }
  return conns;
}

export function pluginGlyphConnections(glyphs: ConnectionGlyph[], pluginGlyphs: ConnectionPluginGlyph[], maxDistance = CONNECTION_DIST): Connection[] {
  const conns: Connection[] = [];
  const pgDist = maxDistance * 1.3;
  for (const pg of pluginGlyphs) {
    if (!isVisibleForConnection(pg)) continue;
    conns.push(
      ...pluginToAmbientConnections(pg, glyphs, pgDist),
      ...pluginToPluginConnections(pg, pluginGlyphs, pgDist * 1.5),
    );
  }
  return conns;
}

function pluginToAmbientConnections(pg: ConnectionPluginGlyph, glyphs: ConnectionGlyph[], maxDistance: number): Connection[] {
  if (maxDistance <= 0) return [];
  const conns: Connection[] = [];
  const maxSq = maxDistance * maxDistance;
  for (const g of glyphs) {
    if (!isVisibleForConnection(g)) continue;
    if (distSq(pg, g) < maxSq) conns.push([pg.glyphId, g.id, dist(pg, g)]);
  }
  return conns;
}

function pluginToPluginConnections(pg: ConnectionPluginGlyph, pluginGlyphs: ConnectionPluginGlyph[], maxDistance: number): Connection[] {
  if (maxDistance <= 0) return [];
  const conns: Connection[] = [];
  const maxSq = maxDistance * maxDistance;
  for (const pg2 of pluginGlyphs) {
    if (pg2.glyphId <= pg.glyphId || !isVisibleForConnection(pg2)) continue;
    if (distSq(pg, pg2) < maxSq) conns.push([pg.glyphId, pg2.glyphId, dist(pg, pg2)]);
  }
  return conns;
}

export function collectGlyphConnections(glyphs: ConnectionGlyph[], pluginGlyphs: ConnectionPluginGlyph[], includePluginGlyphs: boolean): Connection[] {
  const conns = ambientConnections(glyphs);
  if (!includePluginGlyphs) return conns;
  return [...conns, ...pluginGlyphConnections(glyphs, pluginGlyphs)];
}

export function moteAttraction(mote: Point, target: { x: number; y: number; opacity: number }, range: number, strength: number): MoteForce {
  const d = dist(mote, target);
  if (d <= 0 || d >= range || target.opacity <= 0.03) return { ax: 0, ay: 0 };
  const pull = strength * (1 - d / range);
  return {
    ax: ((target.x - mote.x) / d) * pull,
    ay: ((target.y - mote.y) / d) * pull,
  };
}

export function wrappedCoordinate(value: number, size: number, margin: number): number {
  if (value < -margin) return size + margin;
  if (value > size + margin) return -margin;
  return value;
}

export function limitedTrail(trail: Point[], point: Point, maxLength: number): Point[] {
  const next = [...trail, point];
  if (next.length <= maxLength) return next;
  return next.slice(next.length - maxLength);
}

export function connectedGlyphId([a, b]: Connection, glyphId: number): number {
  return a === glyphId ? b : a;
}

export function splitConnectionsForGlyph(connections: Connection[], glyphId: number): Connection[] {
  return connections.filter(([a, b]) => a === glyphId || b === glyphId);
}

export function continuationConnectionsForGlyph(connections: Connection[], glyphId: number, previousGlyphId: number): Connection[] {
  return splitConnectionsForGlyph(connections, glyphId).filter(
    ([a, b]) => !(a === previousGlyphId && b === glyphId) && !(b === previousGlyphId && a === glyphId)
  );
}

export function nearestChainLightningTargets<T extends { id: number; x: number; y: number }>(
  glyphs: T[],
  dest: T,
  maxDistance = CONNECTION_DIST * 1.2,
): T[] {
  return glyphs
    .map((g) => ({ g, d: dist(dest, g) }))
    .filter(({ g, d }) => g.id !== dest.id && d < maxDistance && d > 10)
    .sort((a, b) => a.d - b.d)
    .slice(0, 3)
    .map(({ g }) => g);
}

export function BackgroundAnimation({ layers, animBase, animAccent, lightMode, plugins, glyphSet }: Readonly<{ layers?: AnimationLayers; animBase?: RGB[]; animAccent?: RGB[]; lightMode?: boolean; plugins?: InstalledPlugin[]; glyphSet?: GlyphSet }>) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const layersRef = useRef<AnimationLayers>(layers ?? DEFAULT_LAYERS);
  const animBaseRef = useRef<RGB[]>(animBase ?? DEFAULT_ANIM_BASE);
  const animAccentRef = useRef<RGB[]>(animAccent ?? DEFAULT_ANIM_ACCENT);
  const lightModeRef = useRef(lightMode ?? false);
  const glyphSetRef = useRef<GlyphSet>(glyphSet ?? 'classic');
  const pluginsRef = useRef<InstalledPlugin[]>(plugins ?? []);
  const pluginGlyphsRef = useRef<PluginGlyph[]>([]);
  const [tooltip, setTooltip] = useState<{ x: number; y: number; name: string; type: InstalledPluginType; desc: string } | null>(null);

  // Keep refs in sync without remounting the effect
  useEffect(() => {
    layersRef.current = layers ?? DEFAULT_LAYERS;
  }, [layers]);
  useEffect(() => {
    animBaseRef.current = animBase ?? DEFAULT_ANIM_BASE;
  }, [animBase]);
  useEffect(() => {
    animAccentRef.current = animAccent ?? DEFAULT_ANIM_ACCENT;
  }, [animAccent]);
  useEffect(() => {
    lightModeRef.current = lightMode ?? false;
  }, [lightMode]);
  useEffect(() => {
    glyphSetRef.current = glyphSet ?? 'classic';
  }, [glyphSet]);
  useEffect(() => {
    pluginsRef.current = plugins ?? [];
  }, [plugins]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    let w = 0, h = 0;
    let glyphs: Glyph[] = [];
    let pGlyphs: PluginGlyph[] = pluginGlyphsRef.current;
    let motes: DustMote[] = [];
    let orbs: Orb[] = [];
    let bursts: BurstParticle[] = [];
    let ripples: Ripple[] = [];
    let lightningArcs: LightningArc[] = [];
    let soulTendrils: SoulTendril[] = [];
    let lastTime = 0;
    let frame = 0;
    let nextGlyphId = 10_000; // start high so plugin glyph IDs (0–999) don't collide

    function glyphById(id: number): Glyph | undefined { return glyphs.find(g => g.id === id); }
    function pluginGlyphById(id: number): PluginGlyph | undefined { return pGlyphs.find(pg => pg.glyphId === id); }
    function anyGlyphById(id: number): { x: number; y: number; color: RGB; flash: number; ignitionScale: number; opacity: number; size: number } | undefined {
      return glyphById(id) ?? pluginGlyphById(id);
    }

    // Light themes need higher opacity for elements to be visible on bright backgrounds.
    function oBoost(v: number): number { return lightModeRef.current ? Math.min(v * 3.5, 1) : v; }

    function resize() {
      const dpr = globalThis.devicePixelRatio || 1;
      w = globalThis.innerWidth;
      h = globalThis.innerHeight;
      canvas!.width = w * dpr;
      canvas!.height = h * dpr;
      canvas!.style.width = `${w}px`;
      canvas!.style.height = `${h}px`;
      ctx!.setTransform(dpr, 0, 0, dpr, 0, 0);
    }

    // ── Glyph management ────────────────────────────────────────────────

    function spawnGlyph(): Glyph {
      return {
        id: nextGlyphId++,
        x: rand(40, w - 40),
        y: rand(40, h - 40),
        vx: rand(-0.15, 0.15),
        vy: rand(-0.15, 0.15),
        shape: pick(SHAPES),
        color: pick(animBaseRef.current),
        size: rand(8, 14),
        phase: rand(0, Math.PI * 2),
        opacity: 0,
        targetOpacity: oBoost(rand(0.1, 0.15)),
        flash: 0,
        ignitionScale: 1,
        alive: true,
        age: 0,
        lifespan: Math.floor(rand(2000, 5000)), // 83–208s at 24fps
      };
    }

    function updateGlyphs() {
      for (const g of glyphs) {
        g.age++;
        g.x += g.vx;
        g.y += g.vy;

        // Soft bounce off edges.
        if (g.x < 20 || g.x > w - 20) g.vx *= -1;
        if (g.y < 20 || g.y > h - 20) g.vy *= -1;
        g.x = Math.max(10, Math.min(w - 10, g.x));
        g.y = Math.max(10, Math.min(h - 10, g.y));

        // Gentle drift variation.
        g.vx += rand(-0.003, 0.003);
        g.vy += rand(-0.003, 0.003);
        g.vx = Math.max(-0.25, Math.min(0.25, g.vx));
        g.vy = Math.max(-0.25, Math.min(0.25, g.vy));

        // Lifecycle: fade in, hold, fade out.
        if (g.age > g.lifespan) {
          g.targetOpacity = 0;
          if (g.opacity < 0.002) g.alive = false;
        }
        g.opacity += (g.targetOpacity - g.opacity) * 0.008;

        // Flash decay.
        if (g.flash > 0) g.flash *= 0.95;
        // Ignition scale decay back to 1.
        if (g.ignitionScale > 1) g.ignitionScale = 1 + (g.ignitionScale - 1) * 0.93;
      }

      glyphs = glyphs.filter(g => g.alive);

      // Replenish glyphs.
      while (glyphs.length < GLYPH_COUNT) {
        glyphs.push(spawnGlyph());
      }
    }

    function drawGlyphs(time: number) {
      for (const g of glyphs) {
        if (g.opacity < 0.002) continue;
        const [r, gc, b] = g.color;
        const pulse = Math.sin(time * 0.0008 + g.phase) * 0.25 + 0.75;
        const baseA = g.opacity * pulse;
        const flashA = g.flash * 0.4;
        const a = Math.min(baseA + flashA, 0.5);

        // Outer glow halo.
        const glowR = g.size * 5;
        const grad = ctx!.createRadialGradient(g.x, g.y, 0, g.x, g.y, glowR);
        grad.addColorStop(0, `rgba(${r},${gc},${b},${a * 0.5})`);
        grad.addColorStop(1, `rgba(${r},${gc},${b},0)`);
        ctx!.fillStyle = grad;
        ctx!.fillRect(g.x - glowR, g.y - glowR, glowR * 2, glowR * 2);

        // Shape outline (or filled when igniting).
        const drawSize = g.size * pulse * g.ignitionScale;
        const set = glyphSetRef.current;
        drawGlyphShape(ctx!, set, g.shape, g.x, g.y, drawSize);
        if (g.ignitionScale > 1.1) {
          // Filled during ignition.
          ctx!.fillStyle = `rgba(${r},${gc},${b},${a * 0.8})`;
          ctx!.fill();
        }
        ctx!.strokeStyle = `rgba(${r},${gc},${b},${a * 1.3})`;
        ctx!.lineWidth = set === 'arcane' ? ARCANE_LINE_WIDTH : CLASSIC_LINE_WIDTH;
        ctx!.stroke();
      }
    }

    // ── Plugin Glyph Management ──────────────────────────────────────────

    let nextPluginGlyphId = 0;

    function distributePluginPositions(count: number): { x: number; y: number }[] {
      if (count === 0) return [];
      // Place plugin sigils in the left and right gutters outside the
      // centred max-w-7xl (1280px) content area so they don't hide
      // behind repo cards.
      const contentMaxW = 1280 + 48; // max-w-7xl + p-6 on each side
      const leftGutter  = Math.max((w - contentMaxW) / 2, 0);
      const rightGutter = Math.max((w - contentMaxW) / 2, 0);
      const margin = 50;
      const topMargin = 80;

      // If the viewport is too narrow for gutters (≤ contentMaxW),
      // fall back to a thin strip along the very edges.
      const minGutterW = 100;
      const hasGutters = leftGutter >= minGutterW;

      const positions: { x: number; y: number }[] = [];

      if (hasGutters) {
        // Distribute evenly between left and right gutters
        const usableH = Math.max(h - topMargin * 2, 100);
        const leftCount = Math.ceil(count / 2);
        const rightCount = count - leftCount;

        for (let i = 0; i < leftCount; i++) {
          const slotH = usableH / leftCount;
          positions.push({
            x: margin + rand(0, leftGutter - margin * 2),
            y: topMargin + slotH * (i + 0.5) + rand(-slotH * 0.2, slotH * 0.2),
          });
        }
        for (let i = 0; i < rightCount; i++) {
          const slotH = usableH / rightCount;
          positions.push({
            x: w - rightGutter + margin + rand(0, rightGutter - margin * 2),
            y: topMargin + slotH * (i + 0.5) + rand(-slotH * 0.2, slotH * 0.2),
          });
        }
      } else {
        // Narrow viewport: place along left and right edges
        const edgeW = 60;
        const usableH = Math.max(h - topMargin * 2, 100);
        const leftCount = Math.ceil(count / 2);
        const rightCount = count - leftCount;

        for (let i = 0; i < leftCount; i++) {
          const slotH = usableH / leftCount;
          positions.push({
            x: rand(margin, margin + edgeW),
            y: topMargin + slotH * (i + 0.5) + rand(-slotH * 0.15, slotH * 0.15),
          });
        }
        for (let i = 0; i < rightCount; i++) {
          const slotH = usableH / rightCount;
          positions.push({
            x: rand(w - margin - edgeW, w - margin),
            y: topMargin + slotH * (i + 0.5) + rand(-slotH * 0.15, slotH * 0.15),
          });
        }
      }

      return positions;
    }

    // Compute the horizontal bounds plugin sigils are allowed to drift within.
    function pluginGlyphBounds(): { leftMin: number; leftMax: number; rightMin: number; rightMax: number } {
      const contentMaxW = 1280 + 48;
      const gutter = Math.max((w - contentMaxW) / 2, 0);
      const minGutterW = 100;
      const margin = 40;
      if (gutter >= minGutterW) {
        return {
          leftMin: margin,
          leftMax: gutter - margin,
          rightMin: w - gutter + margin,
          rightMax: w - margin,
        };
      }
      // Narrow viewport: hug the edges
      return {
        leftMin: margin,
        leftMax: margin + 70,
        rightMin: w - margin - 70,
        rightMax: w - margin,
      };
    }

    function reconcilePluginGlyphs() {
      const desired = pluginsRef.current.slice(0, MAX_PLUGIN_GLYPHS);
      const desiredKeys = new Set(desired.map(p => `${p.type}:${p.name}`));
      // Fade out removed plugins
      for (const pg of pGlyphs) {
        if (!desiredKeys.has(pg.key)) {
          pg.targetOpacity = 0;
        }
      }
      // Remove fully faded
      pGlyphs = pGlyphs.filter(pg => pg.opacity > 0.002 || pg.targetOpacity > 0);
      // Add new plugins
      const existingKeys = new Set(pGlyphs.map(pg => pg.key));
      const newPlugins = desired.filter(p => !existingKeys.has(`${p.type}:${p.name}`));
      if (newPlugins.length > 0) {
        const positions = distributePluginPositions(newPlugins.length + pGlyphs.length);
        let posIdx = pGlyphs.length;
        for (const p of newPlugins) {
          const pos = positions[posIdx] ?? { x: rand(80, w - 80), y: rand(80, h - 80) };
          posIdx++;
          pGlyphs.push({
            key: `${p.type}:${p.name}`,
            pluginName: p.name,
            pluginType: p.type,
            shortDescription: p.shortDescription,
            shape: PLUGIN_SHAPE_MAP[p.type],
            color: PLUGIN_COLOUR_MAP[p.type],
            x: pos.x, y: pos.y,
            targetX: pos.x, targetY: pos.y,
            vx: rand(-0.05, 0.05), vy: rand(-0.05, 0.05),
            size: rand(PLUGIN_SIZE_RANGE[p.type][0], PLUGIN_SIZE_RANGE[p.type][1]),
            phase: rand(0, Math.PI * 2),
            opacity: 0,
            targetOpacity: rand(PLUGIN_OPACITY_RANGE[p.type][0], PLUGIN_OPACITY_RANGE[p.type][1]),
            flash: 0,
            ignitionScale: 1,
            glyphId: nextPluginGlyphId++,
          });
        }
      }
      pluginGlyphsRef.current = pGlyphs;
    }

    function updatePluginGlyphs() {
      const bounds = pluginGlyphBounds();
      const midX = w / 2;
      for (const pg of pGlyphs) {
        // Slow drift
        pg.x += pg.vx;
        pg.y += pg.vy;

        // Determine which side this glyph belongs to based on position
        const onLeft = pg.x < midX;
        const xMin = onLeft ? bounds.leftMin : bounds.rightMin;
        const xMax = onLeft ? bounds.leftMax : bounds.rightMax;

        // Soft bounce within gutter bounds
        if (pg.x < xMin || pg.x > xMax) pg.vx *= -1;
        if (pg.y < 60 || pg.y > h - 60) pg.vy *= -1;
        pg.x = Math.max(xMin, Math.min(xMax, pg.x));
        pg.y = Math.max(40, Math.min(h - 40, pg.y));

        // Very gentle drift variation (half of ambient)
        pg.vx += rand(-0.001, 0.001);
        pg.vy += rand(-0.001, 0.001);
        pg.vx = Math.max(-0.1, Math.min(0.1, pg.vx));
        pg.vy = Math.max(-0.1, Math.min(0.1, pg.vy));

        // Smooth opacity transition
        pg.opacity += (pg.targetOpacity - pg.opacity) * 0.012;

        // Flash decay
        if (pg.flash > 0) pg.flash *= 0.93;
        // Ignition scale decay
        if (pg.ignitionScale > 1) pg.ignitionScale = 1 + (pg.ignitionScale - 1) * 0.93;
      }
    }

    function drawPluginGlyphs(time: number) {
      for (const pg of pGlyphs) {
        if (pg.opacity < 0.002) continue;
        const [r, gc, b] = pg.color;
        // Slow breathing pulse (distinct from ambient)
        const pulse = Math.sin(time * 0.0005 + pg.phase) * 0.05 + 1;
        const baseA = pg.opacity * pulse;
        const flashA = pg.flash * 0.5;
        const a = Math.min(baseA + flashA, 0.7);

        // Wide outer glow halo
        const glowR = pg.size * 6;
        const grad = ctx!.createRadialGradient(pg.x, pg.y, 0, pg.x, pg.y, glowR);
        grad.addColorStop(0, `rgba(${r},${gc},${b},${a * 0.4})`);
        grad.addColorStop(0.4, `rgba(${r},${gc},${b},${a * 0.15})`);
        grad.addColorStop(1, `rgba(${r},${gc},${b},0)`);
        ctx!.fillStyle = grad;
        ctx!.fillRect(pg.x - glowR, pg.y - glowR, glowR * 2, glowR * 2);

        // Inner bright core glow
        const coreR = pg.size * 2;
        const coreGrad = ctx!.createRadialGradient(pg.x, pg.y, 0, pg.x, pg.y, coreR);
        coreGrad.addColorStop(0, `rgba(${r},${gc},${b},${a * 0.6})`);
        coreGrad.addColorStop(1, `rgba(${r},${gc},${b},0)`);
        ctx!.fillStyle = coreGrad;
        ctx!.fillRect(pg.x - coreR, pg.y - coreR, coreR * 2, coreR * 2);

        // Draw shape
        const drawSize = pg.size * pulse * pg.ignitionScale;
        ctx!.strokeStyle = `rgba(${r},${gc},${b},${a * 1.5})`;
        const pluginSet = glyphSetRef.current;
        ctx!.lineWidth = pluginSet === 'arcane' ? ARCANE_PLUGIN_LINE_WIDTH : 2.5;
        drawPluginGlyph(ctx!, pluginSet, pg.shape, pg.x, pg.y, drawSize);
        if (pg.ignitionScale > 1.1) {
          ctx!.fillStyle = `rgba(${r},${gc},${b},${a * 0.6})`;
          ctx!.fill();
        }
        ctx!.stroke();
      }
    }

    // ── Connections ─────────────────────────────────────────────────────

    function getConnections(): Connection[] {
      return collectGlyphConnections(glyphs, pGlyphs, layersRef.current.pluginGlyphs);
    }

    function isPluginGlyphId(id: number): boolean {
      return pGlyphs.some(pg => pg.glyphId === id);
    }

    function drawConnections(time: number, connections: Connection[]) {
      for (const [idA, idB, d] of connections) {
        const a = anyGlyphById(idA);
        const b = anyGlyphById(idB);
        if (!a || !b) continue;
        const isPlugin = isPluginGlyphId(idA) || isPluginGlyphId(idB);
        const bothPlugin = isPluginGlyphId(idA) && isPluginGlyphId(idB);
        const maxDist = isPlugin ? CONNECTION_DIST * 1.3 : CONNECTION_DIST;
        const proximity = 1 - d / maxDist;
        const shimmer = 0.7 + Math.sin(time * 0.001 + idA * 0.5 + idB * 0.3) * 0.3;
        const alpha = proximity * shimmer * Math.min(a.opacity, b.opacity) * (isPlugin ? 1.2 : 0.8);
        if (alpha < 0.003) continue;

        const [r, g, bl] = a.color;
        ctx!.beginPath();
        ctx!.moveTo(a.x, a.y);
        ctx!.lineTo(b.x, b.y);
        ctx!.strokeStyle = `rgba(${r},${g},${bl},${alpha})`;
        ctx!.lineWidth = linkLineWidth(bothPlugin, isPlugin);
        if (bothPlugin) {
          ctx!.setLineDash([8, 6]);
        }
        ctx!.stroke();
        if (bothPlugin) {
          ctx!.setLineDash([]);
        }
      }
    }

    // ── Dust motes ──────────────────────────────────────────────────────

    function spawnMote(): DustMote {
      return {
        x: rand(0, w), y: rand(0, h),
        vx: rand(-0.3, 0.3), vy: rand(-0.3, 0.3),
        trail: [],
        color: pick(animBaseRef.current),
        opacity: oBoost(rand(0.03, 0.06)),
      };
    }

    function resetMote(m: DustMote) {
      m.x = rand(0, w);
      m.y = rand(0, h);
      m.trail = [];
    }

    function applyAmbientMoteForces(m: DustMote): { absorbed: boolean; force: MoteForce } {
      const force = { ax: 0, ay: 0 };
      for (const g of glyphs) {
        const d = dist(m, g);
        if (d < 15 && g.opacity > 0.03) {
          g.flash = Math.min(g.flash + 0.3, 1);
          resetMote(m);
          return { absorbed: true, force };
        }
        const attraction = moteAttraction(m, g, 80, 0.02);
        force.ax += attraction.ax;
        force.ay += attraction.ay;
      }
      return { absorbed: false, force };
    }

    function applyPluginMoteForces(m: DustMote): { absorbed: boolean; force: MoteForce } {
      const force = { ax: 0, ay: 0 };
      if (!layersRef.current.pluginGlyphs) return { absorbed: false, force };
      for (const pg of pGlyphs) {
        if (pg.opacity < 0.03) continue;
        const d = dist(m, pg);
        if (d < 25 && pg.opacity > 0.1) {
          pg.flash = Math.min(pg.flash + 0.15, 1);
          resetMote(m);
          return { absorbed: true, force };
        }
        const attraction = moteAttraction(m, pg, 140, 0.04);
        force.ax += attraction.ax;
        force.ay += attraction.ay;
      }
      return { absorbed: false, force };
    }

    function advanceMote(m: DustMote, force: MoteForce) {
      m.vx += force.ax + rand(-0.005, 0.005);
      m.vy += force.ay + rand(-0.005, 0.005);
      m.vx = Math.max(-0.5, Math.min(0.5, m.vx));
      m.vy = Math.max(-0.5, Math.min(0.5, m.vy));
      m.x += m.vx;
      m.y += m.vy;
      m.x = wrappedCoordinate(m.x, w, 10);
      m.y = wrappedCoordinate(m.y, h, 10);
      m.trail = limitedTrail(m.trail, { x: m.x, y: m.y }, 25);
    }

    function updateMotes() {
      for (const m of motes) {
        const ambient = applyAmbientMoteForces(m);
        if (ambient.absorbed) continue;
        const plugin = applyPluginMoteForces(m);
        if (plugin.absorbed) continue;
        advanceMote(m, { ax: ambient.force.ax + plugin.force.ax, ay: ambient.force.ay + plugin.force.ay });
      }

      while (motes.length < MOTE_COUNT) motes.push(spawnMote());
    }

    function drawMotes() {
      for (const m of motes) {
        const [r, g, b] = m.color;

        // Trail.
        if (m.trail.length > 2) {
          ctx!.beginPath();
          ctx!.moveTo(m.trail[0].x, m.trail[0].y);
          for (let i = 1; i < m.trail.length; i++) {
            ctx!.lineTo(m.trail[i].x, m.trail[i].y);
          }
          ctx!.strokeStyle = `rgba(${r},${g},${b},${m.opacity * 0.5})`;
          ctx!.lineWidth = 0.5;
          ctx!.stroke();
        }

        // Dot.
        ctx!.beginPath();
        ctx!.arc(m.x, m.y, 1.2, 0, Math.PI * 2);
        ctx!.fillStyle = `rgba(${r},${g},${b},${m.opacity})`;
        ctx!.fill();
      }
    }

    // ── Orbs ────────────────────────────────────────────────────────────

    function spawnOrb(connections: Connection[]) {
      if (orbs.length >= MAX_ORBS || connections.length === 0) return;
      // Bias toward connections involving plugin glyphs (30% chance to prefer them)
      let conn: Connection;
      if (layersRef.current.pluginGlyphs && pGlyphs.length > 0 && Math.random() < 0.3) {
        const pgConns = connections.filter(([a, b]) => isPluginGlyphId(a) || isPluginGlyphId(b));
        conn = pgConns.length > 0 ? pick(pgConns) : pick(connections);
      } else {
        conn = pick(connections);
      }
      const [i, j] = conn;
      const fromGlyph = Math.random() < 0.5 ? i : j;
      const toGlyph = fromGlyph === i ? j : i;
      orbs.push({
        fromGlyph, toGlyph,
        t: 0,
        speed: rand(0.002, 0.005),
        color: anyGlyphById(fromGlyph)?.color ?? pick(animBaseRef.current),
        size: 1,
      });
    }

    function maybeSpawnOrb(connections: Connection[]) {
      if (Math.random() < 0.025 && orbs.length < MAX_ORBS) {
        spawnOrb(connections);
      }
    }

    function triggerGlyphArrivalEffects(dest: Glyph, orb: Orb, connections: Connection[], enabled: ArrivalEffect[]) {
      if (enabled.length === 0) return;
      const shuffled = [...enabled].sort(() => Math.random() - 0.5);
      triggerEffect(shuffled[0], dest, orb, connections);
      if (enabled.length > 1) triggerEffect(shuffled[1], dest, orb, connections);
    }

    function triggerPluginArrivalEffects(pgDest: PluginGlyph | undefined, enabled: ArrivalEffect[]) {
      if (!pgDest || enabled.length === 0) return;
      spawnBurst(pgDest.x, pgDest.y, pgDest.color);
      ripples.push({ x: pgDest.x, y: pgDest.y, color: pgDest.color, radius: 0, maxRadius: 70, life: 40, maxLife: 40 });
    }

    function appendSplitOrbs(orb: Orb, connections: Connection[], newOrbs: Orb[]) {
      const nextConns = splitConnectionsForGlyph(connections, orb.toGlyph);
      for (const conn of chooseSplitConnections(nextConns)) {
        if (newOrbs.length + orbs.length >= MAX_ORBS) continue;
        newOrbs.push({
          fromGlyph: orb.toGlyph, toGlyph: connectedGlyphId(conn, orb.toGlyph),
          t: 0, speed: rand(0.003, 0.006),
          color: orb.color, size: orb.size * 0.7,
        });
      }
    }

    function appendContinuingOrb(orb: Orb, connections: Connection[], newOrbs: Orb[]) {
      const nextConns = continuationConnectionsForGlyph(connections, orb.toGlyph, orb.fromGlyph);
      if (nextConns.length === 0) return;
      const conn = pick(nextConns);
      newOrbs.push({
        fromGlyph: orb.toGlyph, toGlyph: connectedGlyphId(conn, orb.toGlyph),
        t: 0, speed: rand(0.002, 0.005),
        color: orb.color, size: orb.size,
      });
    }

    function appendFollowUpOrbs(orb: Orb, connections: Connection[], newOrbs: Orb[]) {
      const roll = Math.random();
      if (roll < 0.15) {
        appendSplitOrbs(orb, connections, newOrbs);
        return;
      }
      if (roll < 0.55) appendContinuingOrb(orb, connections, newOrbs);
    }

    function handleOrbArrival(orb: Orb, connections: Connection[], newOrbs: Orb[]) {
      const dest = glyphById(orb.toGlyph);
      const pgDest = pluginGlyphById(orb.toGlyph);
      if (dest) dest.flash = Math.min(dest.flash + 0.5, 1);
      if (pgDest) pgDest.flash = Math.min(pgDest.flash + 0.7, 1);

      const enabled = EFFECTS.filter(e => layersRef.current[e]);
      if (dest) triggerGlyphArrivalEffects(dest, orb, connections, enabled);
      triggerPluginArrivalEffects(pgDest, enabled);
      appendFollowUpOrbs(orb, connections, newOrbs);
    }

    function retainTravelingOrb(orb: Orb, newOrbs: Orb[]) {
      if (!anyGlyphById(orb.fromGlyph) || !anyGlyphById(orb.toGlyph)) return;
      newOrbs.push(orb);
    }

    function updateOrbs(connections: Connection[]) {
      maybeSpawnOrb(connections);

      const newOrbs: Orb[] = [];
      for (const orb of orbs) {
        orb.t += orb.speed;
        if (orb.t < 1) {
          retainTravelingOrb(orb, newOrbs);
          continue;
        }
        handleOrbArrival(orb, connections, newOrbs);
      }
      orbs = newOrbs;
    }

    function drawOrbs() {
      for (const orb of orbs) {
        const from = anyGlyphById(orb.fromGlyph);
        const to = anyGlyphById(orb.toGlyph);
        if (!from || !to) continue;

        const x = from.x + (to.x - from.x) * orb.t;
        const y = from.y + (to.y - from.y) * orb.t;
        const [r, g, b] = orb.color;
        const a = 0.4 * orb.size * Math.sin(orb.t * Math.PI);
        const radius = 4.5 * orb.size;

        // Glow.
        const grad = ctx!.createRadialGradient(x, y, 0, x, y, radius * 5);
        grad.addColorStop(0, `rgba(${r},${g},${b},${a * 0.6})`);
        grad.addColorStop(1, `rgba(${r},${g},${b},0)`);
        ctx!.fillStyle = grad;
        ctx!.fillRect(x - radius * 5, y - radius * 5, radius * 10, radius * 10);

        // Core.
        paintOrbCore(ctx!, glyphSetRef.current, orbSymbol(orb.fromGlyph, orb.toGlyph), x, y, radius, `rgba(${r},${g},${b},${a})`);
      }
    }

    // ── Arrival effects ────────────────────────────────────────────────

    function triggerConstellationFlare(dest: Glyph, connections: Connection[], accent: RGB) {
      for (const conn of splitConnectionsForGlyph(connections, dest.id)) {
        const neighbor = glyphById(connectedGlyphId(conn, dest.id));
        if (neighbor) neighbor.flash = Math.min(neighbor.flash + 0.3, 1);
      }
      ripples.push({ x: dest.x, y: dest.y, color: accent, radius: 0, maxRadius: 50, life: 30, maxLife: 30 });
    }

    function triggerGlyphIgnition(dest: Glyph) {
      dest.ignitionScale = 2.2;
      dest.flash = 1;
    }

    function createLightningSegments(dest: Glyph, target: Glyph): Point[] {
      const segs: Point[] = [{ x: dest.x, y: dest.y }];
      const steps = Math.floor(rand(4, 7));
      for (let s = 1; s <= steps; s++) {
        const frac = s / steps;
        segs.push({
          x: dest.x + (target.x - dest.x) * frac + rand(-15, 15),
          y: dest.y + (target.y - dest.y) * frac + rand(-15, 15),
        });
      }
      segs.push({ x: target.x, y: target.y });
      return segs;
    }

    function triggerChainLightning(dest: Glyph, accent: RGB) {
      for (const target of nearestChainLightningTargets(glyphs, dest)) {
        lightningArcs.push({ segments: createLightningSegments(dest, target), color: accent, life: 18, maxLife: 18 });
        target.flash = Math.min(target.flash + 0.2, 1);
      }
    }

    function triggerPhaseShift(dest: Glyph, accent: RGB) {
      const otherShapes = SHAPES.filter(s => s !== dest.shape);
      dest.shape = pick(otherShapes);
      dest.flash = Math.min(dest.flash + 0.6, 1);
      ripples.push({ x: dest.x, y: dest.y, color: accent, radius: 0, maxRadius: 30, life: 20, maxLife: 20 });
    }

    function triggerSoulSplit(dest: Glyph, accent: RGB) {
      const count = Math.floor(rand(3, 5));
      for (let i = 0; i < count; i++) {
        const angle = rand(0, Math.PI * 2);
        soulTendrils.push({
          points: [{ x: dest.x, y: dest.y }],
          cx: dest.x, cy: dest.y,
          angle,
          curvature: rand(-0.06, 0.06),
          color: accent,
          life: Math.floor(rand(50, 80)),
          maxLife: 80,
          speed: rand(1.5, 3),
        });
      }
    }

    function triggerEffect(fx: ArrivalEffect, dest: Glyph, _orb: Orb, connections: Connection[]) {
      const accent = pick(animAccentRef.current);
      switch (fx) {
        case 'constellationFlare':
          triggerConstellationFlare(dest, connections, accent);
          break;
        case 'glyphIgnition':
          triggerGlyphIgnition(dest);
          break;
        case 'chainLightning':
          triggerChainLightning(dest, accent);
          break;
        case 'phaseShift':
          triggerPhaseShift(dest, accent);
          break;
        case 'soulSplit':
          triggerSoulSplit(dest, accent);
          break;
      }
    }

    // ── Ripples ─────────────────────────────────────────────────────────

    function updateRipples() {
      for (const r of ripples) {
        r.radius += (r.maxRadius - r.radius) * 0.08;
        r.life--;
      }
      ripples = ripples.filter(r => r.life > 0);
    }

    function drawRipples() {
      for (const rp of ripples) {
        const [r, g, b] = rp.color;
        const a = 0.3 * (rp.life / rp.maxLife);
        ctx!.beginPath();
        ctx!.arc(rp.x, rp.y, rp.radius, 0, Math.PI * 2);
        ctx!.strokeStyle = `rgba(${r},${g},${b},${a})`;
        ctx!.lineWidth = 2;
        ctx!.stroke();

        // Inner glow fill for bloom effect.
        if (rp.maxRadius > 40) {
          const grad = ctx!.createRadialGradient(rp.x, rp.y, 0, rp.x, rp.y, rp.radius);
          grad.addColorStop(0, `rgba(${r},${g},${b},${a * 0.3})`);
          grad.addColorStop(1, `rgba(${r},${g},${b},0)`);
          ctx!.fillStyle = grad;
          ctx!.fill();
        }
      }
    }

    // ── Chain Lightning ─────────────────────────────────────────────────

    function updateLightning() {
      for (const arc of lightningArcs) arc.life--;
      lightningArcs = lightningArcs.filter(a => a.life > 0);
    }

    function drawLightning() {
      for (const arc of lightningArcs) {
        const [r, g, b] = arc.color;
        const a = 0.5 * (arc.life / arc.maxLife);
        ctx!.beginPath();
        ctx!.moveTo(arc.segments[0].x, arc.segments[0].y);
        for (let i = 1; i < arc.segments.length; i++) {
          ctx!.lineTo(arc.segments[i].x, arc.segments[i].y);
        }
        ctx!.strokeStyle = `rgba(${r},${g},${b},${a})`;
        ctx!.lineWidth = 2;
        ctx!.lineCap = 'round';
        ctx!.lineJoin = 'round';
        ctx!.stroke();

        // Glow pass.
        ctx!.strokeStyle = `rgba(${r},${g},${b},${a * 0.3})`;
        ctx!.lineWidth = 6;
        ctx!.stroke();
      }
    }

    // ── Soul Tendrils ───────────────────────────────────────────────────

    function updateSoulTendrils() {
      for (const t of soulTendrils) {
        const tip = t.points.at(-1)!;
        t.angle += t.curvature;
        t.points.push({
          x: tip.x + Math.cos(t.angle) * t.speed,
          y: tip.y + Math.sin(t.angle) * t.speed,
        });
        if (t.points.length > 40) t.points.shift();
        t.life--;
      }
      soulTendrils = soulTendrils.filter(t => t.life > 0);
    }

    function drawSoulTendrils() {
      for (const t of soulTendrils) {
        if (t.points.length < 2) continue;
        const [r, g, b] = t.color;
        const lifeFrac = t.life / t.maxLife;

        // Draw trail with fading.
        ctx!.beginPath();
        ctx!.moveTo(t.points[0].x, t.points[0].y);
        for (let i = 1; i < t.points.length; i++) {
          ctx!.lineTo(t.points[i].x, t.points[i].y);
        }
        ctx!.strokeStyle = `rgba(${r},${g},${b},${0.25 * lifeFrac})`;
        ctx!.lineWidth = 1.5;
        ctx!.lineCap = 'round';
        ctx!.stroke();

        // Glow pass.
        ctx!.strokeStyle = `rgba(${r},${g},${b},${0.08 * lifeFrac})`;
        ctx!.lineWidth = 5;
        ctx!.stroke();

        // Tip glow.
        const tip = t.points.at(-1)!;
        const grad = ctx!.createRadialGradient(tip.x, tip.y, 0, tip.x, tip.y, 8);
        grad.addColorStop(0, `rgba(${r},${g},${b},${0.3 * lifeFrac})`);
        grad.addColorStop(1, `rgba(${r},${g},${b},0)`);
        ctx!.fillStyle = grad;
        ctx!.fillRect(tip.x - 8, tip.y - 8, 16, 16);
      }
    }

    // ── Bursts ──────────────────────────────────────────────────────────

    function spawnBurst(x: number, y: number, color: RGB) {
      const count = Math.floor(rand(8, 14));
      for (let i = 0; i < count; i++) {
        const angle = rand(0, Math.PI * 2);
        const speed = rand(1, 3);
        bursts.push({
          x, y,
          vx: Math.cos(angle) * speed,
          vy: Math.sin(angle) * speed,
          color,
          life: Math.floor(rand(45, 80)),
          maxLife: 80,
        });
      }
    }

    function updateBursts() {
      for (const bp of bursts) {
        bp.x += bp.vx;
        bp.y += bp.vy;
        bp.vx *= 0.96;
        bp.vy *= 0.96;
        bp.life--;
      }
      bursts = bursts.filter(bp => bp.life > 0);
    }

    function drawBursts() {
      for (const bp of bursts) {
        const [r, g, b] = bp.color;
        const lifeFrac = bp.life / bp.maxLife;
        const a = 0.5 * lifeFrac;
        const radius = 2 + lifeFrac * 3;

        const grad = ctx!.createRadialGradient(bp.x, bp.y, 0, bp.x, bp.y, radius * 5);
        grad.addColorStop(0, `rgba(${r},${g},${b},${a * 0.6})`);
        grad.addColorStop(1, `rgba(${r},${g},${b},0)`);
        ctx!.fillStyle = grad;
        ctx!.fillRect(bp.x - radius * 5, bp.y - radius * 5, radius * 10, radius * 10);

        ctx!.beginPath();
        ctx!.arc(bp.x, bp.y, radius, 0, Math.PI * 2);
        ctx!.fillStyle = `rgba(${r},${g},${b},${a})`;
        ctx!.fill();
      }
    }

    // ── Main loop ───────────────────────────────────────────────────────

    function shouldRenderFrame(time: number): boolean {
      return time - lastTime >= 42;
    }

    function updateFrameState(L: AnimationLayers): Connection[] {
      if (L.pluginGlyphs && frame % 60 === 0) reconcilePluginGlyphs();
      if (L.pluginGlyphs) updatePluginGlyphs();
      if (L.glyphs) updateGlyphs();
      const connections = L.connections && L.glyphs ? getConnections() : [];
      if (L.dustMotes) updateMotes();
      if (L.orbs && L.glyphs && L.connections) updateOrbs(connections);
      updateBursts();
      updateRipples();
      updateLightning();
      updateSoulTendrils();
      return connections;
    }

    function drawFrameState(time: number, L: AnimationLayers, connections: Connection[]) {
      ctx!.clearRect(0, 0, w, h);
      if (L.dustMotes) drawMotes();
      if (L.connections && L.glyphs) drawConnections(time, connections);
      if (L.glyphs) drawGlyphs(time);
      if (L.pluginGlyphs) drawPluginGlyphs(time);
      if (L.orbs && L.glyphs && L.connections) drawOrbs();
      drawBursts();
      drawRipples();
      drawLightning();
      drawSoulTendrils();
    }

    function renderFrame(time: number) {
      const L = layersRef.current;
      const connections = updateFrameState(L);
      drawFrameState(time, L, connections);
      frame++;
      lastTime = time;
    }

    function loop(time: number) {
      if (shouldRenderFrame(time)) renderFrame(time);
    }

    resize();
    globalThis.addEventListener('resize', resize);

    // Seed initial state.
    for (let i = 0; i < GLYPH_COUNT; i++) {
      const g = spawnGlyph();
      g.opacity = g.targetOpacity; // start visible
      g.age = Math.floor(rand(0, g.lifespan * 0.5)); // stagger lifespans
      glyphs.push(g);
    }
    for (let i = 0; i < MOTE_COUNT; i++) {
      const m = spawnMote();
      // Pre-fill some trail.
      for (let j = 0; j < 10; j++) {
        m.trail.push({ x: m.x - m.vx * j, y: m.y - m.vy * j });
      }
      motes.push(m);
    }
    // Seed a few orbs on existing connections.
    const initConns = getConnections();
    for (let i = 0; i < 4 && initConns.length > 0; i++) {
      spawnOrb(initConns);
    }

    // Initial plugin glyph reconciliation.
    reconcilePluginGlyphs();

    // Paused while the tab is hidden or reduced motion is requested.
    const stopLoop = runWhileActive(loop);

    return () => {
      stopLoop();
      globalThis.removeEventListener('resize', resize);
    };
  }, []);

  // Tooltip hit-testing via document-level mousemove (non-intrusive)
  useEffect(() => {
    const HIT_RADIUS = 40;
    function onMouseMove(e: MouseEvent) {
      const pgs = pluginGlyphsRef.current;
      if (!pgs.length) { setTooltip(null); return; }
      for (const pg of pgs) {
        if (pg.opacity < 0.05) continue;
        const dx = e.clientX - pg.x;
        const dy = e.clientY - pg.y;
        if (dx * dx + dy * dy < HIT_RADIUS * HIT_RADIUS) {
          setTooltip({ x: e.clientX, y: e.clientY, name: pg.pluginName, type: pg.pluginType, desc: pg.shortDescription });
          return;
        }
      }
      setTooltip(null);
    }

    document.addEventListener('mousemove', onMouseMove);
    return () => {
      document.removeEventListener('mousemove', onMouseMove);
    };
  }, []);

  const TYPE_LABELS: Record<InstalledPluginType, { label: string; color: string }> = {
    rune:    { label: 'Rune',    color: 'var(--arc-accent-gold)' },
    aspect:  { label: 'Aspect',  color: 'var(--arc-accent-purple)' },
  };

  return (
    <>
      <canvas
        ref={canvasRef}
        className="fixed inset-0 pointer-events-none"
        style={{ zIndex: -5 }}
      />
      {tooltip && (() => {
        const tooltipWidth = 236; // max-w-[220px] + px-3 padding
        const flipLeft = tooltip.x + tooltipWidth + 16 > globalThis.innerWidth;
        return (
          <div
            className="fixed pointer-events-none"
            style={{
              zIndex: 50,
              left: flipLeft ? tooltip.x - tooltipWidth - 8 : tooltip.x + 16,
              top: tooltip.y - 10,
              transition: 'opacity 0.15s ease',
            }}
          >
            <div className="bg-[var(--arc-bg-deep)]/95 border border-[var(--arc-border)]/60 rounded-lg px-3 py-2 shadow-xl backdrop-blur-sm max-w-[220px]">
              <div className="flex items-center gap-2 mb-0.5">
                <span className="font-semibold text-sm text-[var(--arc-text-primary)]">{tooltip.name}</span>
                <span
                  className="text-[10px] font-medium px-1.5 py-0.5 rounded-full"
                  style={{ color: TYPE_LABELS[tooltip.type].color, backgroundColor: `${TYPE_LABELS[tooltip.type].color}20` }}
                >
                  {TYPE_LABELS[tooltip.type].label}
                </span>
              </div>
              {tooltip.desc && (
                <p className="text-[11px] text-[var(--arc-text-muted)] leading-tight">{tooltip.desc}</p>
              )}
            </div>
          </div>
        );
      })()}
    </>
  );
}
