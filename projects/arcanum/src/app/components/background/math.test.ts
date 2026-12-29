import { describe, expect, it, vi } from 'vitest';

import { dist, distSq, pick, rand } from './math';

function withMockedRandom<T>(value: number, assertion: () => T): T {
  const randomSpy = vi.spyOn(Math, 'random').mockReturnValue(value);
  try {
    return assertion();
  } finally {
    randomSpy.mockRestore();
  }
}

describe('rand', () => {
  it.each([
    { random: 0, min: 10, max: 20, expected: 10 },
    { random: 0.25, min: -10, max: 10, expected: -5 },
    { random: 0.5, min: 10, max: 20, expected: 15 },
    { random: 0.999, min: 10, max: 20, expected: 19.990000000000002 },
    { random: 0.5, min: 7, max: 7, expected: 7 },
  ])('interpolates $random inside [$min, $max)', ({ random, min, max, expected }) => {
    withMockedRandom(random, () => {
      expect(rand(min, max)).toBeCloseTo(expected, 12);
    });
  });
});

describe('pick', () => {
  it.each([
    { random: 0, expected: 'first' },
    { random: 0.24, expected: 'first' },
    { random: 0.25, expected: 'second' },
    { random: 0.5, expected: 'third' },
    { random: 0.999, expected: 'fourth' },
  ])('selects $expected when Math.random returns $random', ({ random, expected }) => {
    withMockedRandom(random, () => {
      expect(pick(['first', 'second', 'third', 'fourth'])).toBe(expected);
    });
  });

  it('throws for an empty array', () => {
    withMockedRandom(0.5, () => {
      expect(() => pick([] as string[])).toThrow('pick() requires a non-empty array');
    });
  });
});

describe('dist', () => {
  it.each([
    { a: { x: 0, y: 0 }, b: { x: 3, y: 4 }, expected: 5 },
    { a: { x: 3, y: 4 }, b: { x: 0, y: 0 }, expected: 5 },
    { a: { x: -2, y: -3 }, b: { x: 1, y: 1 }, expected: 5 },
    { a: { x: 10.5, y: 20.25 }, b: { x: 10.5, y: 20.25 }, expected: 0 },
  ])('calculates Euclidean distance for %#', ({ a, b, expected }) => {
    expect(dist(a, b)).toBeCloseTo(expected, 12);
  });
});

describe('distSq', () => {
  it.each([
    { a: { x: 0, y: 0 }, b: { x: 3, y: 4 }, expected: 25 },
    { a: { x: 3, y: 4 }, b: { x: 0, y: 0 }, expected: 25 },
    { a: { x: -2, y: -3 }, b: { x: 1, y: 1 }, expected: 25 },
    { a: { x: 10.5, y: 20.25 }, b: { x: 10.5, y: 20.25 }, expected: 0 },
  ])('returns the squared distance for %#', ({ a, b, expected }) => {
    expect(distSq(a, b)).toBeCloseTo(expected, 12);
  });

  it('is the exact square of dist', () => {
    const a = { x: 1.25, y: -6.5 };
    const b = { x: -4.75, y: 3.5 };
    expect(distSq(a, b)).toBeCloseTo(dist(a, b) ** 2, 9);
  });
});
