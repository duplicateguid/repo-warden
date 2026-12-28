import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useSavedRepoSet, type SavedRepoListKey } from './useSavedRepoSet';

const apiMock = vi.hoisted(() => ({ updateConfig: vi.fn() }));
const toastMock = vi.hoisted(() => ({ error: vi.fn() }));

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('sonner', () => ({ toast: toastMock }));

const render = (key: SavedRepoListKey = 'pinned_repos') =>
  renderHook(() => useSavedRepoSet(key, 'add', 'remove'));

const sorted = (ids: Set<string>) => [...ids].sort((a, b) => a.localeCompare(b));

describe('useSavedRepoSet', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    apiMock.updateConfig.mockResolvedValue(undefined);
  });

  it.each(['pinned_repos', 'auto_sync_excluded_repos'] as const)('saves the whole list under %s', async (key) => {
    const { result } = render(key);
    act(() => result.current.load(['r1']));

    await act(() => result.current.toggle('r2'));

    expect(apiMock.updateConfig).toHaveBeenCalledWith({ [key]: ['r1', 'r2'] });
    expect(sorted(result.current.ids)).toEqual(['r1', 'r2']);
  });

  it.each([
    { verb: 'add', loaded: [] as string[] },
    { verb: 'remove', loaded: ['r1'] },
  ])('restores the loaded list and says "$verb" when the save fails', async ({ verb, loaded }) => {
    apiMock.updateConfig.mockRejectedValueOnce(new Error('boom'));
    const { result } = render();
    act(() => result.current.load(loaded));

    await act(() => result.current.toggle('r1'));

    expect(sorted(result.current.ids)).toEqual(loaded);
    expect(toastMock.error).toHaveBeenCalledWith(`Failed to ${verb} repo: boom`);
  });

  it('saves again after a failed save', async () => {
    apiMock.updateConfig.mockRejectedValueOnce(new Error('boom'));
    const { result } = render();

    await act(() => result.current.toggle('r1'));
    await act(() => result.current.toggle('r2'));

    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ pinned_repos: ['r2'] });
    expect(sorted(result.current.ids)).toEqual(['r2']);
  });
});
