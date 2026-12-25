import { afterEach, describe, expect, it, vi } from 'vitest';
import { generateId } from './id';

describe('generateId', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('uses crypto.randomUUID when available', () => {
    const expectedId = '11111111-1111-4111-8111-111111111111';
    const randomUUID = vi.fn(() => expectedId);
    vi.stubGlobal('crypto', { randomUUID });

    const id = generateId();
    expect(id).toBe(expectedId);
    expect(randomUUID).toHaveBeenCalledOnce();
  });

  it('returns unique values across calls', () => {
    let nextId = 0;
    const randomUUID = vi.fn(() => `id-${nextId++}`);
    vi.stubGlobal('crypto', { randomUUID });

    const ids = new Set(Array.from({ length: 100 }, () => generateId()));
    expect(ids.size).toBe(100);
    expect(randomUUID).toHaveBeenCalledTimes(100);
  });

  it('falls back to getRandomValues as 32-char hex when randomUUID is missing', () => {
    const getRandomValues = vi.fn((arr: Uint8Array) => {
      for (let i = 0; i < arr.length; i++) arr[i] = i;
      return arr;
    });
    vi.stubGlobal('crypto', { getRandomValues });

    const id = generateId();
    expect(getRandomValues).toHaveBeenCalledOnce();
    expect(id).toMatch(/^[0-9a-f]{32}$/);
    expect(id).toBe('000102030405060708090a0b0c0d0e0f');
  });

  it('does not use Math.random in the fallback path', () => {
    const randomSpy = vi.spyOn(Math, 'random');
    vi.stubGlobal('crypto', {
      getRandomValues: (arr: Uint8Array) => arr,
    });

    generateId();
    expect(randomSpy).not.toHaveBeenCalled();
  });

  it('throws when no secure RNG is available', () => {
    vi.stubGlobal('crypto', undefined);
    expect(() => generateId()).toThrow(/secure random/i);
  });
});
