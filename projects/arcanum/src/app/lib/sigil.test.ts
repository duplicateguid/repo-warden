// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { SIGIL_CENTRE, SIGIL_RADIUS, hashName, romanNumeral, sigilGeometry, sigilPointsAttr } from './sigil';

const NAMES = ['golem', 'example.com', 'alpha-config', 'arcanum', 'beta-service', 'docs-site', 'loom', 'gamma', '', 'a'];

describe('hashName', () => {
  it('is stable and unsigned', () => {
    expect(hashName('arcanum')).toBe(hashName('arcanum'));
    expect(hashName('')).toBe(0x811c9dc5);
    for (const name of NAMES) expect(hashName(name)).toBeGreaterThanOrEqual(0);
  });

  it('separates similar names', () => {
    expect(hashName('golem')).not.toBe(hashName('golem-plugins'));
  });
});

describe('sigilGeometry', () => {
  it('returns the same geometry for the same name', () => {
    expect(sigilGeometry('arcanum')).toEqual(sigilGeometry('arcanum'));
  });

  it.each(NAMES)('keeps %j inside the box with 3 to 7 points', (name) => {
    const g = sigilGeometry(name);
    expect(g.vertices.length).toBeGreaterThanOrEqual(3);
    expect(g.vertices.length).toBeLessThanOrEqual(7);
    for (const p of g.vertices) {
      expect(Math.hypot(p.x - SIGIL_CENTRE, p.y - SIGIL_CENTRE)).toBeCloseTo(SIGIL_RADIUS, 5);
    }
  });

  it.each(NAMES)('draws either a star or an inner figure for %j', (name) => {
    const g = sigilGeometry(name);
    if (g.vertices.length >= 5) {
      expect(g.chords).toHaveLength(g.vertices.length);
      expect(g.innerVertices).toHaveLength(0);
      expect(g.coreRadius).toBe(0);
    } else {
      expect(g.chords).toHaveLength(0);
      expect(g.innerVertices).toHaveLength(g.vertices.length);
      expect(g.coreRadius).toBeGreaterThanOrEqual(5);
      expect(g.coreRadius).toBeLessThanOrEqual(9);
    }
  });

  it('covers both figure kinds across a spread of names', () => {
    const counts = new Set(Array.from({ length: 60 }, (_, i) => sigilGeometry(`repo-${i}`).vertices.length));
    expect(counts.size).toBe(5);
  });
});

describe('sigilPointsAttr', () => {
  it('formats points for an SVG attribute', () => {
    expect(sigilPointsAttr([{ x: 1, y: 2.345 }, { x: 10.06, y: 0 }])).toBe('1.0,2.3 10.1,0.0');
    expect(sigilPointsAttr([])).toBe('');
  });
});

describe('romanNumeral', () => {
  it.each<[number, string]>([
    [1, 'I'], [4, 'IV'], [9, 'IX'], [14, 'XIV'], [40, 'XL'], [90, 'XC'], [400, 'CD'], [1994, 'MCMXCIV'], [3999, 'MMMCMXCIX'],
  ])('writes %i as %s', (value, expected) => {
    expect(romanNumeral(value)).toBe(expected);
  });

  it.each([0, -3, 4000, 1.5, Number.NaN])('returns an empty string for %s', (value) => {
    expect(romanNumeral(value)).toBe('');
  });
});
