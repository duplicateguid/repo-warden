import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FIXTURE_FAMILIARS } from '../skins/fixtureFamiliars';
import { useFamiliars } from './useFamiliars';

const mocks = vi.hoisted(() => ({ listFamiliars: vi.fn(), refresh: vi.fn() }));

vi.mock('../api/client', async (original) => ({
  ...(await original<typeof import('../api/client')>()),
  api: { listFamiliars: mocks.listFamiliars },
}));
vi.mock('../hooks/useLiveRefresh', () => ({
  useLiveRefresh: mocks.refresh,
}));

async function loaded() {
  const hook = renderHook(() => useFamiliars());
  await waitFor(() => expect(hook.result.current.loading).toBe(false));
  return hook;
}

describe('useFamiliars', () => {
  beforeEach(() => mocks.listFamiliars.mockResolvedValue(FIXTURE_FAMILIARS));
  afterEach(() => vi.resetAllMocks());

  it('loads the rows and reports that a tool is set up', async () => {
    const { result } = await loaded();
    expect(result.current).toMatchObject({ data: FIXTURE_FAMILIARS, toolFound: true, error: '' });
  });

  it.each([
    { name: 'a tool without a session registry', over: { available: false, toolFound: true }, want: true },
    { name: 'neither tool', over: { available: false, toolFound: false }, want: false },
  ])('reports $want for $name', async ({ over, want }) => {
    mocks.listFamiliars.mockResolvedValue({ ...FIXTURE_FAMILIARS, ...over });
    expect((await loaded()).result.current.toolFound).toBe(want);
  });

  it.each([
    { thrown: new Error('404'), want: '404' },
    { thrown: 'nope', want: 'Failed to load familiars' },
  ])('reports a failed first load as $want', async ({ thrown, want }) => {
    mocks.listFamiliars.mockRejectedValue(thrown);
    const { result } = await loaded();
    expect(result.current).toMatchObject({ data: null, toolFound: false, error: want });
  });

  it('refreshes on a change and keeps the rows when that fails', async () => {
    const { result } = await loaded();
    mocks.listFamiliars.mockRejectedValue(new Error('gone'));
    const [events, onChange] = mocks.refresh.mock.lastCall!;
    // A pull request fetch counts as a change: it is how a row's PR first appears.
    expect(events).toEqual(['familiar_changed', 'refresh.pr.complete']);
    await act(async () => { onChange(); });
    expect(mocks.listFamiliars).toHaveBeenCalledTimes(2);
    expect(result.current).toMatchObject({ data: FIXTURE_FAMILIARS, toolFound: true, error: 'gone' });
  });

  it.each([
    { kind: 'response', settle: (r: (v: unknown) => void) => r({ ...FIXTURE_FAMILIARS, available: false }) },
    { kind: 'failure', settle: (_: (v: unknown) => void, reject: (e: Error) => void) => reject(new Error('late')) },
  ])('ignores a stale $kind that arrives after a newer one', async ({ settle }) => {
    let resolve!: (v: unknown) => void;
    let reject!: (e: Error) => void;
    mocks.listFamiliars.mockReturnValueOnce(new Promise((res, rej) => { resolve = res; reject = rej; }));
    const { result } = renderHook(() => useFamiliars());
    await act(async () => { result.current.reload(); });
    await act(async () => { settle(resolve, reject); });
    expect(result.current).toMatchObject({ data: FIXTURE_FAMILIARS, error: '' });
  });

  it('loads and returns nothing while the aspect is disabled', async () => {
    const hook = renderHook(({ enabled }) => useFamiliars(enabled), { initialProps: { enabled: false } });
    await act(async () => { hook.result.current.reload(); });
    expect(mocks.listFamiliars).not.toHaveBeenCalled();
    expect(hook.result.current).toMatchObject({ data: null, toolFound: false });

    hook.rerender({ enabled: true });
    await waitFor(() => expect(hook.result.current.data).toEqual(FIXTURE_FAMILIARS));
    hook.rerender({ enabled: false });
    expect(hook.result.current).toMatchObject({ data: null, toolFound: false });
  });
});
