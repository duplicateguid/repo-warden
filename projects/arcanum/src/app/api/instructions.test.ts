import { afterEach, describe, expect, it, vi } from 'vitest';
import { instructionsApi } from './instructions';

const mocks = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock('./request', () => ({ request: mocks.request }));

describe('instructionsApi', () => {
  afterEach(() => vi.clearAllMocks());

  it.each([
    { call: () => instructionsApi.getInstructions(), want: ['/instructions'] },
    { call: () => instructionsApi.refreshInstructions(), want: ['/instructions/refresh', { method: 'POST' }] },
    { call: () => instructionsApi.getInstructionsSetup(), want: ['/instructions/setup'] },
    { call: () => instructionsApi.getInstructionFile('a/b'), want: ['/instructions/files/a%2Fb'] },
    { call: () => instructionsApi.openInstructionFile('abc'), want: ['/instructions/files/abc/open', { method: 'POST' }] },
  ])('requests $want.0', async ({ call, want }) => {
    await call();
    expect(mocks.request).toHaveBeenCalledWith(...want);
  });
});
