import { rand } from './math';
import { PLUGIN_COLOUR_MAP, PLUGIN_OPACITY_RANGE, PLUGIN_SHAPE_MAP, PLUGIN_SIZE_RANGE, drawPluginGlyph } from './pluginShapes';
import type { Scene } from './scene';
import { ARCANE_PLUGIN_LINE_WIDTH } from './shapes';
import type { PluginGlyph } from './types';

const MAX_PLUGIN_GLYPHS = 20;

function distributePluginPositions(s: Scene, count: number): { x: number; y: number }[] {
  if (count === 0) return [];
  // Place plugin sigils in the left and right gutters outside the
  // centred max-w-7xl (1280px) content area so they don't hide
  // behind repo cards.
  const contentMaxW = 1280 + 48; // max-w-7xl + p-6 on each side
  const leftGutter  = Math.max((s.w - contentMaxW) / 2, 0);
  const rightGutter = Math.max((s.w - contentMaxW) / 2, 0);
  const margin = 50;
  const topMargin = 80;

  // If the viewport is too narrow for gutters (≤ contentMaxW),
  // fall back to a thin strip along the very edges.
  const minGutterW = 100;
  const hasGutters = leftGutter >= minGutterW;

  const positions: { x: number; y: number }[] = [];

  if (hasGutters) {
    // Distribute evenly between left and right gutters
    const usableH = Math.max(s.h - topMargin * 2, 100);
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
        x: s.w - rightGutter + margin + rand(0, rightGutter - margin * 2),
        y: topMargin + slotH * (i + 0.5) + rand(-slotH * 0.2, slotH * 0.2),
      });
    }
  } else {
    // Narrow viewport: place along left and right edges
    const edgeW = 60;
    const usableH = Math.max(s.h - topMargin * 2, 100);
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
        x: rand(s.w - margin - edgeW, s.w - margin),
        y: topMargin + slotH * (i + 0.5) + rand(-slotH * 0.15, slotH * 0.15),
      });
    }
  }

  return positions;
}

interface GutterBounds { leftMin: number; leftMax: number; rightMin: number; rightMax: number }

// Compute the horizontal bounds plugin sigils are allowed to drift within.
function pluginGlyphBounds(s: Scene): GutterBounds {
  const contentMaxW = 1280 + 48;
  const gutter = Math.max((s.w - contentMaxW) / 2, 0);
  const minGutterW = 100;
  const margin = 40;
  if (gutter >= minGutterW) {
    return {
      leftMin: margin,
      leftMax: gutter - margin,
      rightMin: s.w - gutter + margin,
      rightMax: s.w - margin,
    };
  }
  // Narrow viewport: hug the edges
  return {
    leftMin: margin,
    leftMax: margin + 70,
    rightMin: s.w - margin - 70,
    rightMax: s.w - margin,
  };
}

export function reconcilePluginGlyphs(s: Scene) {
  const desired = s.settings.current.plugins.slice(0, MAX_PLUGIN_GLYPHS);
  const desiredKeys = new Set(desired.map(p => `${p.type}:${p.name}`));
  // Fade out removed plugins
  for (const pg of s.pGlyphs) {
    if (!desiredKeys.has(pg.key)) {
      pg.targetOpacity = 0;
    }
  }
  // Remove fully faded
  s.pGlyphs = s.pGlyphs.filter(pg => pg.opacity > 0.002 || pg.targetOpacity > 0);
  // Add new plugins
  const existingKeys = new Set(s.pGlyphs.map(pg => pg.key));
  const newPlugins = desired.filter(p => !existingKeys.has(`${p.type}:${p.name}`));
  if (newPlugins.length > 0) {
    const positions = distributePluginPositions(s, newPlugins.length + s.pGlyphs.length);
    let posIdx = s.pGlyphs.length;
    for (const p of newPlugins) {
      const pos = positions[posIdx] ?? { x: rand(80, s.w - 80), y: rand(80, s.h - 80) };
      posIdx++;
      s.pGlyphs.push({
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
        glyphId: s.nextPluginGlyphId++,
      });
    }
  }
}

function advancePluginGlyph(s: Scene, pg: PluginGlyph, bounds: GutterBounds) {
  // Slow drift
  pg.x += pg.vx;
  pg.y += pg.vy;

  // Determine which side this glyph belongs to based on position
  const onLeft = pg.x < s.w / 2;
  const xMin = onLeft ? bounds.leftMin : bounds.rightMin;
  const xMax = onLeft ? bounds.leftMax : bounds.rightMax;

  // Soft bounce within gutter bounds
  if (pg.x < xMin || pg.x > xMax) pg.vx *= -1;
  if (pg.y < 60 || pg.y > s.h - 60) pg.vy *= -1;
  pg.x = Math.max(xMin, Math.min(xMax, pg.x));
  pg.y = Math.max(40, Math.min(s.h - 40, pg.y));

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

export function updatePluginGlyphs(s: Scene) {
  const bounds = pluginGlyphBounds(s);
  for (const pg of s.pGlyphs) advancePluginGlyph(s, pg, bounds);
}

export function drawPluginGlyphs(s: Scene, time: number) {
  for (const pg of s.pGlyphs) {
    if (pg.opacity < 0.002) continue;
    const [r, gc, b] = pg.color;
    // Slow breathing pulse (distinct from ambient)
    const pulse = Math.sin(time * 0.0005 + pg.phase) * 0.05 + 1;
    const baseA = pg.opacity * pulse;
    const flashA = pg.flash * 0.5;
    const a = Math.min(baseA + flashA, 0.7);

    // Wide outer glow halo
    const glowR = pg.size * 6;
    const grad = s.ctx.createRadialGradient(pg.x, pg.y, 0, pg.x, pg.y, glowR);
    grad.addColorStop(0, `rgba(${r},${gc},${b},${a * 0.4})`);
    grad.addColorStop(0.4, `rgba(${r},${gc},${b},${a * 0.15})`);
    grad.addColorStop(1, `rgba(${r},${gc},${b},0)`);
    s.ctx.fillStyle = grad;
    s.ctx.fillRect(pg.x - glowR, pg.y - glowR, glowR * 2, glowR * 2);

    // Inner bright core glow
    const coreR = pg.size * 2;
    const coreGrad = s.ctx.createRadialGradient(pg.x, pg.y, 0, pg.x, pg.y, coreR);
    coreGrad.addColorStop(0, `rgba(${r},${gc},${b},${a * 0.6})`);
    coreGrad.addColorStop(1, `rgba(${r},${gc},${b},0)`);
    s.ctx.fillStyle = coreGrad;
    s.ctx.fillRect(pg.x - coreR, pg.y - coreR, coreR * 2, coreR * 2);

    // Draw shape
    const drawSize = pg.size * pulse * pg.ignitionScale;
    s.ctx.strokeStyle = `rgba(${r},${gc},${b},${a * 1.5})`;
    const pluginSet = s.settings.current.glyphSet;
    s.ctx.lineWidth = pluginSet === 'arcane' ? ARCANE_PLUGIN_LINE_WIDTH : 2.5;
    drawPluginGlyph(s.ctx, pluginSet, pg.shape, pg.x, pg.y, drawSize);
    if (pg.ignitionScale > 1.1) {
      s.ctx.fillStyle = `rgba(${r},${gc},${b},${a * 0.6})`;
      s.ctx.fill();
    }
    s.ctx.stroke();
  }
}
