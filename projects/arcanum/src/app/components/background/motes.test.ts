import { describe, expect, it } from 'vitest';

import { limitedTrail, wrappedCoordinate } from './math';
import { moteAttraction } from './motes';

describe('mote helpers', () => {
  it.each([
    [{ x: 0, y: 0 }, { x: 10, y: 0, opacity: 0.5 }, 80, 0.02, { ax: 0.0175, ay: 0 }],
    [{ x: 0, y: 0 }, { x: 80, y: 0, opacity: 0.5 }, 80, 0.02, { ax: 0, ay: 0 }],
    [{ x: 0, y: 0 }, { x: 10, y: 0, opacity: 0.03 }, 80, 0.02, { ax: 0, ay: 0 }],
    [{ x: 1, y: 1 }, { x: 1, y: 1, opacity: 0.5 }, 80, 0.02, { ax: 0, ay: 0 }],
  ])('calculates attraction force for %#', (mote, target, range, strength, expected) => {
    expect(moteAttraction(mote, target, range, strength).ax).toBeCloseTo(expected.ax);
    expect(moteAttraction(mote, target, range, strength).ay).toBeCloseTo(expected.ay);
  });

  it.each([
    [-11, 100, 10, 110],
    [111, 100, 10, -10],
    [50, 100, 10, 50],
  ])('wraps coordinates around the canvas edge', (value, size, margin, expected) => {
    expect(wrappedCoordinate(value, size, margin)).toBe(expected);
  });

  it('keeps only the newest trail points', () => {
    const trail = [{ x: 0, y: 0 }, { x: 1, y: 1 }];

    expect(limitedTrail(trail, { x: 2, y: 2 }, 2)).toEqual([{ x: 1, y: 1 }, { x: 2, y: 2 }]);
  });
});
