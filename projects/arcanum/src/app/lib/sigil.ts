/**
 * Deterministic sigil geometry for a repository name.
 *
 * The Tarot card style draws one sigil per repo. It has to be the same every
 * time the page renders and on every machine, so it is derived from the name
 * alone with a small string hash: no randomness and no stored state.
 */

export interface SigilPoint {
  x: number;
  y: number;
}

export interface SigilGeometry {
  /** Outer figure vertices, in a 100×100 box centred on (50, 50). */
  vertices: SigilPoint[];
  /** Star chords joining the vertices. Empty when the figure has under five points. */
  chords: [SigilPoint, SigilPoint][];
  /** Inner figure drawn when there are too few points for a star. */
  innerVertices: SigilPoint[];
  /** Radius of the centre circle; 0 when the figure is a star. */
  coreRadius: number;
}

export const SIGIL_CENTRE = 50;
export const SIGIL_RADIUS = 36;
const INNER_RADIUS = 16;
const MIN_POINTS = 3;
const POINT_CHOICES = 5;
/** A star needs at least five points; fewer would retrace the outline. */
const STAR_MIN_POINTS = 5;

/** FNV-1a, 32-bit. Small, stable, and good enough to spread short names. */
export function hashName(name: string): number {
  let hash = 0x811c9dc5;
  for (let i = 0; i < name.length; i++) {
    hash ^= name.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193);
  }
  return hash >>> 0;
}

function ring(count: number, radius: number, rotation: number): SigilPoint[] {
  return Array.from({ length: count }, (_, i) => {
    const angle = rotation + (2 * Math.PI * i) / count;
    return {
      x: SIGIL_CENTRE + radius * Math.cos(angle),
      y: SIGIL_CENTRE + radius * Math.sin(angle),
    };
  });
}

export function sigilGeometry(name: string): SigilGeometry {
  const hash = hashName(name);
  const count = MIN_POINTS + (hash % POINT_CHOICES);
  const rotation = (((hash >>> 8) & 0xff) / 255) * Math.PI;
  const vertices = ring(count, SIGIL_RADIUS, rotation);

  if (count < STAR_MIN_POINTS) {
    return {
      vertices,
      chords: [],
      innerVertices: ring(count, INNER_RADIUS, rotation + Math.PI / count),
      coreRadius: 5 + ((hash >>> 16) % 5),
    };
  }

  const step = 2 + ((hash >>> 16) % 2);
  const chords = vertices.map((from, i): [SigilPoint, SigilPoint] => [from, vertices[(i + step) % count]]);
  return { vertices, chords, innerVertices: [], coreRadius: 0 };
}

/** `x,y x,y …` for an SVG `points` attribute, rounded to keep the markup short. */
export function sigilPointsAttr(points: SigilPoint[]): string {
  return points.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ');
}

const ROMAN: [number, string][] = [
  [1000, 'M'], [900, 'CM'], [500, 'D'], [400, 'CD'], [100, 'C'], [90, 'XC'],
  [50, 'L'], [40, 'XL'], [10, 'X'], [9, 'IX'], [5, 'V'], [4, 'IV'], [1, 'I'],
];

/** Roman numeral for a card's position. Returns '' for anything it cannot write. */
export function romanNumeral(value: number): string {
  if (!Number.isInteger(value) || value < 1 || value > 3999) return '';
  let rest = value;
  let out = '';
  for (const [amount, glyph] of ROMAN) {
    while (rest >= amount) {
      out += glyph;
      rest -= amount;
    }
  }
  return out;
}
