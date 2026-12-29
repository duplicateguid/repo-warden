// @vitest-environment node
import { expect, it } from 'vitest';

import { reconnectDelay } from './backoff';

it.each([
  [0, 1000],
  [1, 2000],
  [4, 16_000],
  [5, 30_000],
  [10_000, 30_000],
])('after %i earlier failures waits %i ms', (attempt, expected) => {
  expect(reconnectDelay(attempt)).toBe(expected);
});
