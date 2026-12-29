import { pick, rand } from './math';
import { oBoost, type Scene } from './scene';
import { ARCANE_LINE_WIDTH, CLASSIC_LINE_WIDTH, SHAPES, drawGlyphShape } from './shapes';
import type { Glyph } from './types';

export const GLYPH_COUNT = 35;

export function spawnGlyph(s: Scene): Glyph {
  return {
    id: s.nextGlyphId++,
    x: rand(40, s.w - 40),
    y: rand(40, s.h - 40),
    vx: rand(-0.15, 0.15),
    vy: rand(-0.15, 0.15),
    shape: pick(SHAPES),
    color: pick(s.settings.current.animBase),
    size: rand(8, 14),
    phase: rand(0, Math.PI * 2),
    opacity: 0,
    targetOpacity: oBoost(s, rand(0.1, 0.15)),
    flash: 0,
    ignitionScale: 1,
    alive: true,
    age: 0,
    lifespan: Math.floor(rand(2000, 5000)), // 83–208s at 24fps
  };
}

function advanceGlyph(s: Scene, g: Glyph) {
  g.age++;
  g.x += g.vx;
  g.y += g.vy;

  // Soft bounce off edges.
  if (g.x < 20 || g.x > s.w - 20) g.vx *= -1;
  if (g.y < 20 || g.y > s.h - 20) g.vy *= -1;
  g.x = Math.max(10, Math.min(s.w - 10, g.x));
  g.y = Math.max(10, Math.min(s.h - 10, g.y));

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

export function updateGlyphs(s: Scene) {
  for (const g of s.glyphs) advanceGlyph(s, g);

  s.glyphs = s.glyphs.filter(g => g.alive);

  // Replenish glyphs.
  while (s.glyphs.length < GLYPH_COUNT) {
    s.glyphs.push(spawnGlyph(s));
  }
}

export function drawGlyphs(s: Scene, time: number) {
  for (const g of s.glyphs) {
    if (g.opacity < 0.002) continue;
    const [r, gc, b] = g.color;
    const pulse = Math.sin(time * 0.0008 + g.phase) * 0.25 + 0.75;
    const baseA = g.opacity * pulse;
    const flashA = g.flash * 0.4;
    const a = Math.min(baseA + flashA, 0.5);

    // Outer glow halo.
    const glowR = g.size * 5;
    const grad = s.ctx.createRadialGradient(g.x, g.y, 0, g.x, g.y, glowR);
    grad.addColorStop(0, `rgba(${r},${gc},${b},${a * 0.5})`);
    grad.addColorStop(1, `rgba(${r},${gc},${b},0)`);
    s.ctx.fillStyle = grad;
    s.ctx.fillRect(g.x - glowR, g.y - glowR, glowR * 2, glowR * 2);

    // Shape outline (or filled when igniting).
    const drawSize = g.size * pulse * g.ignitionScale;
    const set = s.settings.current.glyphSet;
    drawGlyphShape(s.ctx, set, g.shape, g.x, g.y, drawSize);
    if (g.ignitionScale > 1.1) {
      // Filled during ignition.
      s.ctx.fillStyle = `rgba(${r},${gc},${b},${a * 0.8})`;
      s.ctx.fill();
    }
    s.ctx.strokeStyle = `rgba(${r},${gc},${b},${a * 1.3})`;
    s.ctx.lineWidth = set === 'arcane' ? ARCANE_LINE_WIDTH : CLASSIC_LINE_WIDTH;
    s.ctx.stroke();
  }
}
