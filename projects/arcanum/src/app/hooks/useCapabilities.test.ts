import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useCapabilities } from './useCapabilities';

const apiMock = vi.hoisted(() => ({
  getVersion: vi.fn(),
}));

vi.mock('../api/client', () => ({
  api: apiMock,
}));

const darwin = {
  os: 'darwin',
  service_management: false,
  in_app_update: false,
  bare_url: false,
  zellij_reaper: false,
};

describe('useCapabilities', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('returns what the server reports', async () => {
    apiMock.getVersion.mockResolvedValue({ version: '1.10.0', capabilities: darwin });

    const { result } = renderHook(() => useCapabilities());

    expect(result.current).toBeUndefined();
    await waitFor(() => expect(result.current).toEqual(darwin));
  });

  it.each([
    ['a server older than the field', () => Promise.resolve({ version: '1.9.10' })],
    ['a failed request', () => Promise.reject(new Error('offline'))],
  ])('stays unknown for %s', async (_name, respond) => {
    apiMock.getVersion.mockImplementation(respond);

    const { result } = renderHook(() => useCapabilities());

    await waitFor(() => expect(apiMock.getVersion).toHaveBeenCalledTimes(1));
    expect(result.current).toBeUndefined();
  });

  it('ignores an answer that arrives after unmount', async () => {
    let answer: (value: unknown) => void = () => undefined;
    apiMock.getVersion.mockReturnValue(new Promise((resolve) => { answer = resolve; }));

    const { result, unmount } = renderHook(() => useCapabilities());
    unmount();
    answer({ version: '1.10.0', capabilities: darwin });
    await Promise.resolve();

    expect(result.current).toBeUndefined();
  });
});
