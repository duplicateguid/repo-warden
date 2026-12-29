import { CONNECTION_DIST, collectGlyphConnections, linkLineWidth, type Connection } from './connections';
import { anyGlyphById, type Scene } from './scene';

export function getConnections(s: Scene): Connection[] {
  return collectGlyphConnections(s.glyphs, s.pGlyphs, s.settings.current.layers.pluginGlyphs);
}

export function isPluginGlyphId(s: Scene, id: number): boolean {
  return s.pGlyphs.some(pg => pg.glyphId === id);
}

export function drawConnections(s: Scene, time: number, connections: Connection[]) {
  for (const [idA, idB, d] of connections) {
    const a = anyGlyphById(s, idA);
    const b = anyGlyphById(s, idB);
    if (!a || !b) continue;
    const isPlugin = isPluginGlyphId(s, idA) || isPluginGlyphId(s, idB);
    const bothPlugin = isPluginGlyphId(s, idA) && isPluginGlyphId(s, idB);
    const maxDist = isPlugin ? CONNECTION_DIST * 1.3 : CONNECTION_DIST;
    const proximity = 1 - d / maxDist;
    const shimmer = 0.7 + Math.sin(time * 0.001 + idA * 0.5 + idB * 0.3) * 0.3;
    const alpha = proximity * shimmer * Math.min(a.opacity, b.opacity) * (isPlugin ? 1.2 : 0.8);
    if (alpha < 0.003) continue;

    const [r, g, bl] = a.color;
    s.ctx.beginPath();
    s.ctx.moveTo(a.x, a.y);
    s.ctx.lineTo(b.x, b.y);
    s.ctx.strokeStyle = `rgba(${r},${g},${bl},${alpha})`;
    s.ctx.lineWidth = linkLineWidth(bothPlugin, isPlugin);
    if (bothPlugin) {
      s.ctx.setLineDash([8, 6]);
    }
    s.ctx.stroke();
    if (bothPlugin) {
      s.ctx.setLineDash([]);
    }
  }
}
