import type { Point } from './math';

// ── Glyph shapes ──────────────────────────────────────────────────────────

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

export function fourPointStarPoints(x: number, y: number, r: number): Point[] {
  return Array.from({ length: 8 }, (_, i) => {
    const a = (i / 8) * Math.PI * 2 - Math.PI / 2;
    const rad = i % 2 === 0 ? r : r * 0.3;
    return { x: x + Math.cos(a) * rad, y: y + Math.sin(a) * rad };
  });
}
