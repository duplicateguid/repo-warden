import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { job, RUNTIME } from './jobsFixture';
import { JOBS_LOAD_FAILED, JOBS_POLL_MS, refreshJobs, useJobs } from './jobStore';

const mocks = vi.hoisted(() => ({
  listJobs: vi.fn(),
  getJobRuntime: vi.fn(),
  live: vi.fn(),
  visible: true,
}));

vi.mock('../../api/client', () => ({ api: { listJobs: mocks.listJobs, getJobRuntime: mocks.getJobRuntime } }));
vi.mock('../../hooks/useLiveRefresh', () => ({ useLiveRefresh: mocks.live }));
vi.mock('../../hooks/useVisibleInterval', () => ({ documentVisible: () => mocks.visible }));

const running = job({ state: 'running', finishedAt: undefined });
const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const setVisible = async (visible: boolean) => {
  mocks.visible = visible;
  await act(async () => {
    document.dispatchEvent(new Event('visibilitychange'));
  });
};

describe('the jobs store', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    mocks.visible = true;
    mocks.listJobs.mockResolvedValue({ jobs: [running] });
    mocks.getJobRuntime.mockResolvedValue(RUNTIME);
  });
  afterEach(() => vi.useRealTimers());

  async function mount() {
    const view = renderHook(() => useJobs());
    await advance(0);
    return view;
  }

  it('reads once on load, for all who use it', async () => {
    const first = await mount();
    const second = await mount();
    expect(mocks.listJobs).toHaveBeenCalledOnce();
    expect(second.result.current).toEqual({ jobs: [running], runtime: RUNTIME, loaded: true, error: '' });
    first.unmount();
    second.unmount();
  });

  it('reads again every 3 s while a job is unfinished, and not after', async () => {
    const view = await mount();
    await advance(JOBS_POLL_MS);
    expect(mocks.listJobs).toHaveBeenCalledTimes(2);
    mocks.listJobs.mockResolvedValue({ jobs: [job()] });
    await advance(JOBS_POLL_MS);
    expect(mocks.listJobs).toHaveBeenCalledTimes(3);
    await advance(JOBS_POLL_MS * 5);
    expect(mocks.listJobs).toHaveBeenCalledTimes(3);
    view.unmount();
  });

  it('stops while the page is hidden, and reads once when it is visible again', async () => {
    const view = await mount();
    await setVisible(false);
    await advance(JOBS_POLL_MS * 3);
    expect(mocks.listJobs).toHaveBeenCalledOnce();
    await setVisible(true);
    expect(mocks.listJobs).toHaveBeenCalledTimes(2);
    view.unmount();
    await advance(JOBS_POLL_MS * 3);
    await setVisible(true);
    expect(mocks.listJobs).toHaveBeenCalledTimes(2);
  });

  it('never has two reads at once, and follows one asked for meanwhile', async () => {
    let answer: (value: unknown) => void = () => {};
    mocks.listJobs.mockReturnValueOnce(new Promise((resolve) => { answer = resolve; }));
    const view = await mount();
    void refreshJobs();
    void refreshJobs();
    await advance(JOBS_POLL_MS * 2);
    expect(mocks.listJobs).toHaveBeenCalledOnce();
    await act(async () => answer({ jobs: [] }));
    expect(mocks.listJobs).toHaveBeenCalledTimes(2);
    view.unmount();
  });

  it('reads again on either end event', async () => {
    mocks.listJobs.mockResolvedValue({ jobs: [] });
    const view = await mount();
    const [types, onEnd] = mocks.live.mock.calls[0] as [string[], () => void];
    expect(types).toEqual(['job.ended', 'command.complete']);
    await act(async () => onEnd());
    expect(mocks.listJobs).toHaveBeenCalledTimes(2);
    view.unmount();
  });

  it('keeps the jobs of the last good read, and says why the next failed', async () => {
    const view = await mount();
    mocks.listJobs.mockRejectedValueOnce('boom');
    mocks.getJobRuntime.mockRejectedValue(new Error('no'));
    await advance(JOBS_POLL_MS);
    expect(view.result.current).toMatchObject({ jobs: [running], error: JOBS_LOAD_FAILED, runtime: RUNTIME });
    await advance(JOBS_POLL_MS);
    expect(view.result.current.error).toBe('');
    view.unmount();
  });
});
