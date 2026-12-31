import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { InstructionsReport } from '../../api/client';
import { FIXTURE_INSTRUCTIONS } from '../../skins/fixtureInstructions';
import { INSTRUCTIONS_RELOAD_MS, useInstructions } from './useInstructions';

const mocks = vi.hoisted(() => ({ get: vi.fn(), refresh: vi.fn(), toast: vi.fn() }));

vi.mock('../../api/client', async (original) => ({
  ...(await original<typeof import('../../api/client')>()),
  api: { getInstructions: mocks.get, refreshInstructions: mocks.refresh },
}));
vi.mock('sonner', () => ({ toast: { error: mocks.toast } }));

const at = (checkedAt: string): InstructionsReport => ({ ...FIXTURE_INSTRUCTIONS, checkedAt });
const OLD = at('2026-01-01T00:00:00Z');
const NEW = at('2026-01-03T00:00:00Z');

describe('useInstructions', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.useRealTimers();
    mocks.get.mockResolvedValue(OLD);
    mocks.refresh.mockResolvedValue(NEW);
  });

  const mount = async () => {
    const hook = renderHook(() => useInstructions());
    await waitFor(() => expect(hook.result.current.loading).toBe(false));
    return hook;
  };

  it('loads the report', async () => {
    const { result } = await mount();
    expect(result.current.data).toEqual(OLD);
    expect(result.current.error).toBe('');
  });

  it.each([
    { thrown: new Error('boom'), want: 'boom' },
    { thrown: 'odd', want: 'Failed to load instruction files' },
  ])('says why a load failed: $want', async ({ thrown, want }) => {
    mocks.get.mockRejectedValue(thrown);
    const { result } = await mount();
    expect(result.current.error).toBe(want);
    expect(result.current.data).toBeNull();
  });

  it('publishes a refresh, and keeps it over an older answer', async () => {
    const { result } = await mount();
    await act(() => result.current.refresh());
    expect(result.current.data).toEqual(NEW);
    await act(async () => result.current.reload());
    expect(result.current.data).toEqual(NEW);
    expect(result.current.refreshing).toBe(false);
  });

  it('keeps the report when a refresh fails, and says so', async () => {
    mocks.refresh.mockRejectedValue(new Error('no'));
    const { result } = await mount();
    await act(() => result.current.refresh());
    expect(result.current.data).toEqual(OLD);
    expect(mocks.toast).toHaveBeenCalledWith('Failed to refresh instruction files: no');
  });

  it('does not pile up loads behind a slow one', async () => {
    mocks.get.mockReturnValue(new Promise(() => {}));
    const { result } = renderHook(() => useInstructions());
    act(() => result.current.reload());
    expect(mocks.get).toHaveBeenCalledTimes(1);
  });

  it('reads the report again from time to time', async () => {
    vi.useFakeTimers();
    renderHook(() => useInstructions());
    await act(() => vi.advanceTimersByTimeAsync(INSTRUCTIONS_RELOAD_MS));
    expect(mocks.get).toHaveBeenCalledTimes(2);
    vi.useRealTimers();
  });
});
