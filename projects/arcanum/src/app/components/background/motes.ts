import { dist, limitedTrail, pick, rand, wrappedCoordinate, type Point } from './math';
import { oBoost, type Scene } from './scene';
import type { DustMote } from './types';

export const MOTE_COUNT = 40;

export interface MoteForce {
  ax: number;
  ay: number;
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

export function spawnMote(s: Scene): DustMote {
  return {
    x: rand(0, s.w), y: rand(0, s.h),
    vx: rand(-0.3, 0.3), vy: rand(-0.3, 0.3),
    trail: [],
    color: pick(s.settings.current.animBase),
    opacity: oBoost(s, rand(0.03, 0.06)),
  };
}

function resetMote(s: Scene, m: DustMote) {
  m.x = rand(0, s.w);
  m.y = rand(0, s.h);
  m.trail = [];
}

function applyAmbientMoteForces(s: Scene, m: DustMote): { absorbed: boolean; force: MoteForce } {
  const force = { ax: 0, ay: 0 };
  for (const g of s.glyphs) {
    const d = dist(m, g);
    if (d < 15 && g.opacity > 0.03) {
      g.flash = Math.min(g.flash + 0.3, 1);
      resetMote(s, m);
      return { absorbed: true, force };
    }
    const attraction = moteAttraction(m, g, 80, 0.02);
    force.ax += attraction.ax;
    force.ay += attraction.ay;
  }
  return { absorbed: false, force };
}

function applyPluginMoteForces(s: Scene, m: DustMote): { absorbed: boolean; force: MoteForce } {
  const force = { ax: 0, ay: 0 };
  if (!s.settings.current.layers.pluginGlyphs) return { absorbed: false, force };
  for (const pg of s.pGlyphs) {
    if (pg.opacity < 0.03) continue;
    const d = dist(m, pg);
    if (d < 25 && pg.opacity > 0.1) {
      pg.flash = Math.min(pg.flash + 0.15, 1);
      resetMote(s, m);
      return { absorbed: true, force };
    }
    const attraction = moteAttraction(m, pg, 140, 0.04);
    force.ax += attraction.ax;
    force.ay += attraction.ay;
  }
  return { absorbed: false, force };
}

function advanceMote(s: Scene, m: DustMote, force: MoteForce) {
  m.vx += force.ax + rand(-0.005, 0.005);
  m.vy += force.ay + rand(-0.005, 0.005);
  m.vx = Math.max(-0.5, Math.min(0.5, m.vx));
  m.vy = Math.max(-0.5, Math.min(0.5, m.vy));
  m.x += m.vx;
  m.y += m.vy;
  m.x = wrappedCoordinate(m.x, s.w, 10);
  m.y = wrappedCoordinate(m.y, s.h, 10);
  m.trail = limitedTrail(m.trail, { x: m.x, y: m.y }, 25);
}

export function updateMotes(s: Scene) {
  for (const m of s.motes) {
    const ambient = applyAmbientMoteForces(s, m);
    if (ambient.absorbed) continue;
    const plugin = applyPluginMoteForces(s, m);
    if (plugin.absorbed) continue;
    advanceMote(s, m, { ax: ambient.force.ax + plugin.force.ax, ay: ambient.force.ay + plugin.force.ay });
  }

  while (s.motes.length < MOTE_COUNT) s.motes.push(spawnMote(s));
}

export function drawMotes(s: Scene) {
  for (const m of s.motes) {
    const [r, g, b] = m.color;

    // Trail.
    if (m.trail.length > 2) {
      s.ctx.beginPath();
      s.ctx.moveTo(m.trail[0].x, m.trail[0].y);
      for (let i = 1; i < m.trail.length; i++) {
        s.ctx.lineTo(m.trail[i].x, m.trail[i].y);
      }
      s.ctx.strokeStyle = `rgba(${r},${g},${b},${m.opacity * 0.5})`;
      s.ctx.lineWidth = 0.5;
      s.ctx.stroke();
    }

    // Dot.
    s.ctx.beginPath();
    s.ctx.arc(m.x, m.y, 1.2, 0, Math.PI * 2);
    s.ctx.fillStyle = `rgba(${r},${g},${b},${m.opacity})`;
    s.ctx.fill();
  }
}
