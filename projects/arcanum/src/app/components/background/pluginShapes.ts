import type { InstalledPluginType } from '../../api/client';
import type { Point } from './math';
import { diamondPoints, fourPointStarPoints, regularPolygonPoints, traceClosedPath, type GlyphSet } from './shapes';
import type { RGB } from './types';

// ── Plugin glyph shapes ───────────────────────────────────────────────────

export type PluginShapeType = 'doubleHex' | 'facetedGem' | 'fourPointStar';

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
