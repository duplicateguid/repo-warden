import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Job } from '../api/client';
import { useResumedCommand } from './useResumedCommand';

const listJobs = vi.hoisted(() => vi.fn());
vi.mock('../api/client', () => ({ api: { listJobs } }));

const job = (id: string, over: Partial<Job> = {}): Job => (
  { id, kind: 'command', label: 'x', state: 'running', steps: [], createdAt: '', repoId: 'repo', ...over }
);

describe('useResumedCommand', () => {
  beforeEach(() => { listJobs.mockReset(); });

  it.each([
    ['the newest that runs', 'repo', [job('ended', { state: 'done' }), job('new'), job('old')], 'new'],
    ['one that waits', 'repo', [job('waits', { state: 'queued' })], 'waits'],
    ['one without a repository', undefined, [job('other'), job('none', { repoId: undefined })], 'none'],
  ])('resumes %s', async (_name, repoId, jobs, want) => {
    listJobs.mockResolvedValue({ jobs });
    const resume = vi.fn().mockResolvedValue(undefined);
    renderHook(() => useResumedCommand({ repoId, resume }));
    await waitFor(() => expect(resume).toHaveBeenCalledTimes(1));
    expect(resume.mock.calls[0][0].id).toBe(want);
    expect(listJobs).toHaveBeenCalledExactlyOnceWith(repoId);
  });

  it('leaves other jobs, and those not picked, alone', async () => {
    const picks = vi.fn().mockReturnValue(false);
    listJobs.mockResolvedValue({ jobs: [job('agent', { kind: 'agent' as Job['kind'] }), job('command')] });
    const resume = vi.fn();
    renderHook(() => useResumedCommand({ repoId: 'repo', picks, resume }));
    await waitFor(() => expect(picks).toHaveBeenCalledTimes(1));
    expect(picks.mock.calls[0][0].id).toBe('command');
    expect(resume).not.toHaveBeenCalled();
  });

  it('resumes nothing when the jobs cannot be listed', async () => {
    listJobs.mockRejectedValue(new Error('no'));
    const resume = vi.fn();
    renderHook(() => useResumedCommand({ resume }));
    await waitFor(() => expect(listJobs).toHaveBeenCalled());
    expect(resume).not.toHaveBeenCalled();
  });

  it('stops with the pane, before and after the list arrives', async () => {
    let arrive!: (value: { jobs: Job[] }) => void;
    listJobs.mockReturnValueOnce(new Promise(resolve => { arrive = resolve; }));
    const resume = vi.fn().mockResolvedValue(undefined);
    renderHook(() => useResumedCommand({ repoId: 'repo', resume })).unmount();
    arrive({ jobs: [job('late')] });
    await Promise.resolve();
    expect(resume).not.toHaveBeenCalled();

    listJobs.mockResolvedValueOnce({ jobs: [job('shown')] });
    const { unmount } = renderHook(() => useResumedCommand({ repoId: 'repo', resume }));
    await waitFor(() => expect(resume).toHaveBeenCalledTimes(1));
    const signal = resume.mock.calls[0][1] as AbortSignal;
    expect(signal.aborted).toBe(false);
    unmount();
    expect(signal.aborted).toBe(true);
  });
});
