import { runWhileActive } from '../../lib/animationLoop';
import type { Connection } from './connections';
import { drawBursts, drawLightning, drawRipples, drawSoulTendrils, updateBursts, updateLightning, updateRipples, updateSoulTendrils } from './effects';
import { GLYPH_COUNT, drawGlyphs, spawnGlyph, updateGlyphs } from './glyphs';
import { drawConnections, getConnections } from './links';
import { rand } from './math';
import { MOTE_COUNT, drawMotes, spawnMote, updateMotes } from './motes';
import { drawOrbs, spawnOrb, updateOrbs } from './orbs';
import { drawPluginGlyphs, reconcilePluginGlyphs, updatePluginGlyphs } from './pluginGlyphs';
import { createScene, indexGlyphs, type Scene } from './scene';
import type { AnimationLayers, PluginGlyph } from './types';

function shouldRenderFrame(s: Scene, time: number): boolean {
  return time - s.lastTime >= 42;
}

function updateFrameState(s: Scene, L: AnimationLayers): Connection[] {
  if (L.pluginGlyphs && s.frame % 60 === 0) reconcilePluginGlyphs(s);
  if (L.pluginGlyphs) updatePluginGlyphs(s);
  if (L.glyphs) updateGlyphs(s);
  indexGlyphs(s);
  const connections = L.connections && L.glyphs ? getConnections(s) : [];
  if (L.dustMotes) updateMotes(s);
  if (L.orbs && L.glyphs && L.connections) updateOrbs(s, connections);
  updateBursts(s);
  updateRipples(s);
  updateLightning(s);
  updateSoulTendrils(s);
  return connections;
}

function drawFrameState(s: Scene, time: number, L: AnimationLayers, connections: Connection[]) {
  s.ctx.clearRect(0, 0, s.w, s.h);
  if (L.dustMotes) drawMotes(s);
  if (L.connections && L.glyphs) drawConnections(s, time, connections);
  if (L.glyphs) drawGlyphs(s, time);
  if (L.pluginGlyphs) drawPluginGlyphs(s, time);
  if (L.orbs && L.glyphs && L.connections) drawOrbs(s);
  drawBursts(s);
  drawRipples(s);
  drawLightning(s);
  drawSoulTendrils(s);
}

function renderFrame(s: Scene, time: number) {
  const L = s.settings.current.layers;
  const connections = updateFrameState(s, L);
  drawFrameState(s, time, L, connections);
  s.frame++;
  s.lastTime = time;
}

function loop(s: Scene, time: number) {
  if (shouldRenderFrame(s, time)) renderFrame(s, time);
}

function resize(s: Scene, canvas: HTMLCanvasElement) {
  const dpr = globalThis.devicePixelRatio || 1;
  s.w = globalThis.innerWidth;
  s.h = globalThis.innerHeight;
  canvas.width = s.w * dpr;
  canvas.height = s.h * dpr;
  canvas.style.width = `${s.w}px`;
  canvas.style.height = `${s.h}px`;
  s.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
}

function seedScene(s: Scene) {
  for (let i = 0; i < GLYPH_COUNT; i++) {
    const g = spawnGlyph(s);
    g.opacity = g.targetOpacity; // start visible
    g.age = Math.floor(rand(0, g.lifespan * 0.5)); // stagger lifespans
    s.glyphs.push(g);
  }
  for (let i = 0; i < MOTE_COUNT; i++) {
    const m = spawnMote(s);
    // Pre-fill some trail.
    for (let j = 0; j < 10; j++) {
      m.trail.push({ x: m.x - m.vx * j, y: m.y - m.vy * j });
    }
    s.motes.push(m);
  }
  indexGlyphs(s);
  // Seed a few orbs on existing connections.
  const initConns = getConnections(s);
  for (let i = 0; i < 4 && initConns.length > 0; i++) {
    spawnOrb(s, initConns);
  }

  // Initial plugin glyph reconciliation.
  reconcilePluginGlyphs(s);
}

export interface RunningAnimation {
  /** The plugin glyphs as last drawn, for hit-testing. */
  pluginGlyphs: () => readonly PluginGlyph[];
  stop: () => void;
}

/** Start the animation on `canvas`. It pauses while the tab is hidden or reduced motion is requested. */
export function startAnimation(canvas: HTMLCanvasElement, ctx: CanvasRenderingContext2D, settings: Scene['settings']): RunningAnimation {
  const s = createScene(ctx, settings);
  const onResize = () => resize(s, canvas);
  onResize();
  globalThis.addEventListener('resize', onResize);
  seedScene(s);
  const stopLoop = runWhileActive((time) => loop(s, time));

  return {
    pluginGlyphs: () => s.pGlyphs,
    stop: () => {
      stopLoop();
      globalThis.removeEventListener('resize', onResize);
    },
  };
}
