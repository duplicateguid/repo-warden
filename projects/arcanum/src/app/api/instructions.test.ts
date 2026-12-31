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
    { call: () => instructionsApi.previewInstructionSetup('playbook'), want: ['/instructions/setup/playbook/preview', { method: 'POST' }] },
    { call: () => instructionsApi.installInstructionSetup('playbook'), want: ['/instructions/setup/playbook/install', { method: 'POST' }] },
    { call: () => instructionsApi.getInstructionSetupStatus('a/b'), want: ['/instructions/setup/a%2Fb/status'] },
    { call: () => instructionsApi.cancelInstructionSetup('playbook'), want: ['/instructions/setup/playbook/install', { method: 'DELETE' }] },
  ])('requests $want.0', async ({ call, want }) => {
    await call();
    expect(mocks.request).toHaveBeenCalledWith(...want);
  });
});
