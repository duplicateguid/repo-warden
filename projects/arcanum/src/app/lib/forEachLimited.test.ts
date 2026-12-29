// @vitest-environment node
import { describe, expect, it, vi } from 'vitest';
import { forEachLimited } from './forEachLimited';

describe('forEachLimited', () => {
  it.each([
    { count: 0, limit: 3, most: 0 },
    { count: 2, limit: 3, most: 2 },
    { count: 10, limit: 3, most: 3 },
    { count: 4, limit: 1, most: 1 },
  ])('runs $count items with at most $most at once for a limit of $limit', async ({ count, limit, most }) => {
    const items = Array.from({ length: count }, (_, i) => i);
    const seen: number[] = [];
    let running = 0;
    let peak = 0;
    await forEachLimited(items, limit, async (item) => {
      running += 1;
      peak = Math.max(peak, running);
      await new Promise((resolve) => setTimeout(resolve, 0));
      running -= 1;
      seen.push(item);
    });
    expect(peak).toBe(most);
    expect([...seen].sort((a, b) => a - b)).toEqual(items);
  });

  it('goes on after a failed item', async () => {
    const task = vi.fn((item: number) => (item === 0 ? Promise.reject(new Error('boom')) : Promise.resolve()));
    await expect(forEachLimited([0, 1, 2], 1, task)).resolves.toBeUndefined();
    expect(task).toHaveBeenCalledTimes(3);
  });
});
