import { dist, distSq } from './math';

export const CONNECTION_DIST = 400;

export type Connection = [number, number, number];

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
