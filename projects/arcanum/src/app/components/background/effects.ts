import { connectedGlyphId, nearestChainLightningTargets, splitConnectionsForGlyph, type Connection } from './connections';
import { pick, rand, type Point } from './math';
import { glyphById, type Scene } from './scene';
import { SHAPES } from './shapes';
import type { ArrivalEffect, Glyph, RGB } from './types';

// ── Arrival effects ────────────────────────────────────────────────

function triggerConstellationFlare(s: Scene, dest: Glyph, connections: Connection[], accent: RGB) {
  for (const conn of splitConnectionsForGlyph(connections, dest.id)) {
    const neighbor = glyphById(s, connectedGlyphId(conn, dest.id));
    if (neighbor) neighbor.flash = Math.min(neighbor.flash + 0.3, 1);
  }
  s.ripples.push({ x: dest.x, y: dest.y, color: accent, radius: 0, maxRadius: 50, life: 30, maxLife: 30 });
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

function triggerChainLightning(s: Scene, dest: Glyph, accent: RGB) {
  for (const target of nearestChainLightningTargets(s.glyphs, dest)) {
    s.lightningArcs.push({ segments: createLightningSegments(dest, target), color: accent, life: 18, maxLife: 18 });
    target.flash = Math.min(target.flash + 0.2, 1);
  }
}

function triggerPhaseShift(s: Scene, dest: Glyph, accent: RGB) {
  const otherShapes = SHAPES.filter(s => s !== dest.shape);
  dest.shape = pick(otherShapes);
  dest.flash = Math.min(dest.flash + 0.6, 1);
  s.ripples.push({ x: dest.x, y: dest.y, color: accent, radius: 0, maxRadius: 30, life: 20, maxLife: 20 });
}

function triggerSoulSplit(s: Scene, dest: Glyph, accent: RGB) {
  const count = Math.floor(rand(3, 5));
  for (let i = 0; i < count; i++) {
    const angle = rand(0, Math.PI * 2);
    s.soulTendrils.push({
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

export function triggerEffect(s: Scene, fx: ArrivalEffect, dest: Glyph, connections: Connection[]) {
  const accent = pick(s.settings.current.animAccent);
  switch (fx) {
    case 'constellationFlare':
      triggerConstellationFlare(s, dest, connections, accent);
      break;
    case 'glyphIgnition':
      triggerGlyphIgnition(dest);
      break;
    case 'chainLightning':
      triggerChainLightning(s, dest, accent);
      break;
    case 'phaseShift':
      triggerPhaseShift(s, dest, accent);
      break;
    case 'soulSplit':
      triggerSoulSplit(s, dest, accent);
      break;
  }
}

// ── Ripples ─────────────────────────────────────────────────────────

export function updateRipples(s: Scene) {
  for (const r of s.ripples) {
    r.radius += (r.maxRadius - r.radius) * 0.08;
    r.life--;
  }
  s.ripples = s.ripples.filter(r => r.life > 0);
}

export function drawRipples(s: Scene) {
  for (const rp of s.ripples) {
    const [r, g, b] = rp.color;
    const a = 0.3 * (rp.life / rp.maxLife);
    s.ctx.beginPath();
    s.ctx.arc(rp.x, rp.y, rp.radius, 0, Math.PI * 2);
    s.ctx.strokeStyle = `rgba(${r},${g},${b},${a})`;
    s.ctx.lineWidth = 2;
    s.ctx.stroke();

    // Inner glow fill for bloom effect.
    if (rp.maxRadius > 40) {
      const grad = s.ctx.createRadialGradient(rp.x, rp.y, 0, rp.x, rp.y, rp.radius);
      grad.addColorStop(0, `rgba(${r},${g},${b},${a * 0.3})`);
      grad.addColorStop(1, `rgba(${r},${g},${b},0)`);
      s.ctx.fillStyle = grad;
      s.ctx.fill();
    }
  }
}

// ── Chain Lightning ─────────────────────────────────────────────────

export function updateLightning(s: Scene) {
  for (const arc of s.lightningArcs) arc.life--;
  s.lightningArcs = s.lightningArcs.filter(a => a.life > 0);
}

export function drawLightning(s: Scene) {
  for (const arc of s.lightningArcs) {
    const [r, g, b] = arc.color;
    const a = 0.5 * (arc.life / arc.maxLife);
    s.ctx.beginPath();
    s.ctx.moveTo(arc.segments[0].x, arc.segments[0].y);
    for (let i = 1; i < arc.segments.length; i++) {
      s.ctx.lineTo(arc.segments[i].x, arc.segments[i].y);
    }
    s.ctx.strokeStyle = `rgba(${r},${g},${b},${a})`;
    s.ctx.lineWidth = 2;
    s.ctx.lineCap = 'round';
    s.ctx.lineJoin = 'round';
    s.ctx.stroke();

    // Glow pass.
    s.ctx.strokeStyle = `rgba(${r},${g},${b},${a * 0.3})`;
    s.ctx.lineWidth = 6;
    s.ctx.stroke();
  }
}

// ── Soul Tendrils ───────────────────────────────────────────────────

export function updateSoulTendrils(s: Scene) {
  for (const t of s.soulTendrils) {
    const tip = t.points.at(-1)!;
    t.angle += t.curvature;
    t.points.push({
      x: tip.x + Math.cos(t.angle) * t.speed,
      y: tip.y + Math.sin(t.angle) * t.speed,
    });
    if (t.points.length > 40) t.points.shift();
    t.life--;
  }
  s.soulTendrils = s.soulTendrils.filter(t => t.life > 0);
}

export function drawSoulTendrils(s: Scene) {
  for (const t of s.soulTendrils) {
    if (t.points.length < 2) continue;
    const [r, g, b] = t.color;
    const lifeFrac = t.life / t.maxLife;

    // Draw trail with fading.
    s.ctx.beginPath();
    s.ctx.moveTo(t.points[0].x, t.points[0].y);
    for (let i = 1; i < t.points.length; i++) {
      s.ctx.lineTo(t.points[i].x, t.points[i].y);
    }
    s.ctx.strokeStyle = `rgba(${r},${g},${b},${0.25 * lifeFrac})`;
    s.ctx.lineWidth = 1.5;
    s.ctx.lineCap = 'round';
    s.ctx.stroke();

    // Glow pass.
    s.ctx.strokeStyle = `rgba(${r},${g},${b},${0.08 * lifeFrac})`;
    s.ctx.lineWidth = 5;
    s.ctx.stroke();

    // Tip glow.
    const tip = t.points.at(-1)!;
    const grad = s.ctx.createRadialGradient(tip.x, tip.y, 0, tip.x, tip.y, 8);
    grad.addColorStop(0, `rgba(${r},${g},${b},${0.3 * lifeFrac})`);
    grad.addColorStop(1, `rgba(${r},${g},${b},0)`);
    s.ctx.fillStyle = grad;
    s.ctx.fillRect(tip.x - 8, tip.y - 8, 16, 16);
  }
}

// ── Bursts ──────────────────────────────────────────────────────────

export function spawnBurst(s: Scene, x: number, y: number, color: RGB) {
  const count = Math.floor(rand(8, 14));
  for (let i = 0; i < count; i++) {
    const angle = rand(0, Math.PI * 2);
    const speed = rand(1, 3);
    s.bursts.push({
      x, y,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed,
      color,
      life: Math.floor(rand(45, 80)),
      maxLife: 80,
    });
  }
}

export function updateBursts(s: Scene) {
  for (const bp of s.bursts) {
    bp.x += bp.vx;
    bp.y += bp.vy;
    bp.vx *= 0.96;
    bp.vy *= 0.96;
    bp.life--;
  }
  s.bursts = s.bursts.filter(bp => bp.life > 0);
}

export function drawBursts(s: Scene) {
  for (const bp of s.bursts) {
    const [r, g, b] = bp.color;
    const lifeFrac = bp.life / bp.maxLife;
    const a = 0.5 * lifeFrac;
    const radius = 2 + lifeFrac * 3;

    const grad = s.ctx.createRadialGradient(bp.x, bp.y, 0, bp.x, bp.y, radius * 5);
    grad.addColorStop(0, `rgba(${r},${g},${b},${a * 0.6})`);
    grad.addColorStop(1, `rgba(${r},${g},${b},0)`);
    s.ctx.fillStyle = grad;
    s.ctx.fillRect(bp.x - radius * 5, bp.y - radius * 5, radius * 10, radius * 10);

    s.ctx.beginPath();
    s.ctx.arc(bp.x, bp.y, radius, 0, Math.PI * 2);
    s.ctx.fillStyle = `rgba(${r},${g},${b},${a})`;
    s.ctx.fill();
  }
}
