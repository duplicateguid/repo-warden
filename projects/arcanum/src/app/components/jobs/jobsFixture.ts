import type { Job } from '../../api/client';

/** A finished command job of the repository `r1`, with what a test changes. */
export function job(change: Partial<Job> = {}): Job {
  return {
    id: 'j1',
    kind: 'command',
    repoId: 'r1',
    label: 'git gc',
    state: 'done',
    steps: [],
    createdAt: '2026-01-01T10:00:00Z',
    startedAt: '2026-01-01T10:00:00Z',
    finishedAt: '2026-01-01T10:03:10Z',
    ...change,
  };
}

export const REPOS = [{ id: 'r1', name: 'golem' }];
export const RUNTIME = { present: true, running: true, version: '4.0.5' };
