import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { GolemAchievement, GolemStatsResponse } from '../api/client';

const apiMock = vi.hoisted(() => ({ getGolemStats: vi.fn() }));
vi.mock('../api/client', () => ({ api: apiMock }));

import { GOLEM, GOLEM_ACHIEVEMENTS } from '../skins/golemFixture';
import { useAchievements } from './useAchievements';

const REPO_ID = 'repo-1';
const OWN: GolemAchievement[] = [{ id: 'quick-fix', title: 'Quick fix', description: 'back to passing', earned: true, progress: 1 }];

function response(achievements: GolemAchievement[], overrides: Partial<GolemStatsResponse> = {}): GolemStatsResponse {
  const summary = { achievements } as GolemStatsResponse['summary'];
  return { available: true, summary, ...overrides };
}

describe('useAchievements', () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it.each([
    { name: "golem's own, when its stats plugin answered", stats: response(GOLEM_ACHIEVEMENTS, { golem: GOLEM }), fromGolem: true, available: true },
    { name: 'the ones Arcanum works out, when it did not', stats: response(OWN), fromGolem: false, available: true },
    { name: 'nothing to show, when golem saved nothing', stats: response(OWN, { available: false }), fromGolem: false, available: false },
  ])('gives $name', async ({ stats, fromGolem, available }) => {
    apiMock.getGolemStats.mockResolvedValue(stats);
    const { result } = renderHook(() => useAchievements(REPO_ID, 7));

    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(apiMock.getGolemStats).toHaveBeenCalledWith(REPO_ID, 7);
    expect(result.current).toMatchObject({ achievements: stats.summary.achievements, fromGolem, available, error: '' });
  });

  it('asks for nothing without a repository', () => {
    const { result } = renderHook(() => useAchievements(null, 30));
    expect(result.current).toMatchObject({ achievements: [], loading: false, available: false, error: '' });
    expect(apiMock.getGolemStats).not.toHaveBeenCalled();
  });

  it('says why a load failed, and loads again when asked', async () => {
    apiMock.getGolemStats.mockRejectedValueOnce(new Error('boom'));
    const { result } = renderHook(() => useAchievements(REPO_ID, 30));
    await waitFor(() => expect(result.current.error).toBe('Could not read the achievements.'));
    expect(result.current.achievements).toEqual([]);

    apiMock.getGolemStats.mockResolvedValue(response(OWN));
    act(() => result.current.reload());
    await waitFor(() => expect(result.current.achievements).toEqual(OWN));
    expect(result.current.error).toBe('');
  });

  it('shows no answer for another window, and drops one that comes late', async () => {
    let answerFirst: (stats: GolemStatsResponse) => void = () => {};
    apiMock.getGolemStats.mockReturnValueOnce(new Promise<GolemStatsResponse>((resolve) => { answerFirst = resolve; }));
    apiMock.getGolemStats.mockResolvedValue(response(GOLEM_ACHIEVEMENTS, { golem: GOLEM }));
    const { result, rerender } = renderHook(({ days }) => useAchievements(REPO_ID, days), { initialProps: { days: 7 } });

    rerender({ days: 0 });
    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.achievements).toEqual(GOLEM_ACHIEVEMENTS));
    await act(async () => answerFirst(response(OWN)));
    expect(result.current.achievements).toEqual(GOLEM_ACHIEVEMENTS);
  });
});
