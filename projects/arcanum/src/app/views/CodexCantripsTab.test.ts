// @vitest-environment node
import { describe, expect, it } from 'vitest';

import { cantripFilterLabel } from './CodexCantripsTab';

describe('cantripFilterLabel', () => {
  const counts = { total: 9, core: 4, user: 5 };

  it('labels the "all" filter with the total count', () => {
    expect(cantripFilterLabel('all', counts)).toBe('All (9)');
  });

  it('labels the "core" filter with the core count', () => {
    expect(cantripFilterLabel('core', counts)).toBe('Core (4)');
  });

  it('labels the "user" filter with the user count', () => {
    expect(cantripFilterLabel('user', counts)).toBe('User (5)');
  });
});
