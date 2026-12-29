import { chooseSplitConnections, connectedGlyphId, continuationConnectionsForGlyph, splitConnectionsForGlyph, type Connection } from './connections';
import { spawnBurst, triggerEffect } from './effects';
import { isPluginGlyphId } from './links';
import { pick, rand } from './math';
import { anyGlyphById, glyphById, pluginGlyphById, type Scene } from './scene';
import { orbSymbol, paintOrbCore } from './shapes';
import { EFFECTS, type ArrivalEffect, type Glyph, type Orb, type PluginGlyph } from './types';

const MAX_ORBS = 22;

export function spawnOrb(s: Scene, connections: Connection[]) {
  if (s.orbs.length >= MAX_ORBS || connections.length === 0) return;
  // Bias toward connections involving plugin glyphs (30% chance to prefer them)
  let conn: Connection;
  if (s.settings.current.layers.pluginGlyphs && s.pGlyphs.length > 0 && Math.random() < 0.3) {
    const pgConns = connections.filter(([a, b]) => isPluginGlyphId(s, a) || isPluginGlyphId(s, b));
    conn = pgConns.length > 0 ? pick(pgConns) : pick(connections);
  } else {
    conn = pick(connections);
  }
  const [i, j] = conn;
  const fromGlyph = Math.random() < 0.5 ? i : j;
  const toGlyph = fromGlyph === i ? j : i;
  s.orbs.push({
    fromGlyph, toGlyph,
    t: 0,
    speed: rand(0.002, 0.005),
    color: anyGlyphById(s, fromGlyph)?.color ?? pick(s.settings.current.animBase),
    size: 1,
  });
}

function maybeSpawnOrb(s: Scene, connections: Connection[]) {
  if (Math.random() < 0.025 && s.orbs.length < MAX_ORBS) {
    spawnOrb(s, connections);
  }
}

function triggerGlyphArrivalEffects(s: Scene, dest: Glyph, connections: Connection[], enabled: ArrivalEffect[]) {
  if (enabled.length === 0) return;
  const shuffled = [...enabled].sort(() => Math.random() - 0.5);
  triggerEffect(s, shuffled[0], dest, connections);
  if (enabled.length > 1) triggerEffect(s, shuffled[1], dest, connections);
}

function triggerPluginArrivalEffects(s: Scene, pgDest: PluginGlyph | undefined, enabled: ArrivalEffect[]) {
  if (!pgDest || enabled.length === 0) return;
  spawnBurst(s, pgDest.x, pgDest.y, pgDest.color);
  s.ripples.push({ x: pgDest.x, y: pgDest.y, color: pgDest.color, radius: 0, maxRadius: 70, life: 40, maxLife: 40 });
}

function appendSplitOrbs(s: Scene, orb: Orb, connections: Connection[], newOrbs: Orb[]) {
  const nextConns = splitConnectionsForGlyph(connections, orb.toGlyph);
  for (const conn of chooseSplitConnections(nextConns)) {
    if (newOrbs.length + s.orbs.length >= MAX_ORBS) continue;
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

function appendFollowUpOrbs(s: Scene, orb: Orb, connections: Connection[], newOrbs: Orb[]) {
  const roll = Math.random();
  if (roll < 0.15) {
    appendSplitOrbs(s, orb, connections, newOrbs);
    return;
  }
  if (roll < 0.55) appendContinuingOrb(orb, connections, newOrbs);
}

function handleOrbArrival(s: Scene, orb: Orb, connections: Connection[], newOrbs: Orb[]) {
  const dest = glyphById(s, orb.toGlyph);
  const pgDest = pluginGlyphById(s, orb.toGlyph);
  if (dest) dest.flash = Math.min(dest.flash + 0.5, 1);
  if (pgDest) pgDest.flash = Math.min(pgDest.flash + 0.7, 1);

  const enabled = EFFECTS.filter(e => s.settings.current.layers[e]);
  if (dest) triggerGlyphArrivalEffects(s, dest, connections, enabled);
  triggerPluginArrivalEffects(s, pgDest, enabled);
  appendFollowUpOrbs(s, orb, connections, newOrbs);
}

function retainTravelingOrb(s: Scene, orb: Orb, newOrbs: Orb[]) {
  if (!anyGlyphById(s, orb.fromGlyph) || !anyGlyphById(s, orb.toGlyph)) return;
  newOrbs.push(orb);
}

export function updateOrbs(s: Scene, connections: Connection[]) {
  maybeSpawnOrb(s, connections);

  const newOrbs: Orb[] = [];
  for (const orb of s.orbs) {
    orb.t += orb.speed;
    if (orb.t < 1) {
      retainTravelingOrb(s, orb, newOrbs);
      continue;
    }
    handleOrbArrival(s, orb, connections, newOrbs);
  }
  s.orbs = newOrbs;
}

export function drawOrbs(s: Scene) {
  for (const orb of s.orbs) {
    const from = anyGlyphById(s, orb.fromGlyph);
    const to = anyGlyphById(s, orb.toGlyph);
    if (!from || !to) continue;

    const x = from.x + (to.x - from.x) * orb.t;
    const y = from.y + (to.y - from.y) * orb.t;
    const [r, g, b] = orb.color;
    const a = 0.4 * orb.size * Math.sin(orb.t * Math.PI);
    const radius = 4.5 * orb.size;

    // Glow.
    const grad = s.ctx.createRadialGradient(x, y, 0, x, y, radius * 5);
    grad.addColorStop(0, `rgba(${r},${g},${b},${a * 0.6})`);
    grad.addColorStop(1, `rgba(${r},${g},${b},0)`);
    s.ctx.fillStyle = grad;
    s.ctx.fillRect(x - radius * 5, y - radius * 5, radius * 10, radius * 10);

    // Core.
    paintOrbCore(s.ctx, s.settings.current.glyphSet, orbSymbol(orb.fromGlyph, orb.toGlyph), x, y, radius, `rgba(${r},${g},${b},${a})`);
  }
}
