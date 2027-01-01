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

/** A running agent session of Claude in `r1`, with what a test changes. */
export const sessionJob = (change: Partial<Job> = {}): Job =>
  job({
    id: 'ses',
    kind: 'session',
    label: 'Claude in golem',
    state: 'running',
    finishedAt: undefined,
    session: { tool: 'claude', kind: 'work', id: 's1' },
    ...change,
  });

/** What makes an unfinished job an ended one. */
export const ENDED = { state: 'done', finishedAt: '2026-01-01T10:03:10Z' } as const;

/** A running fix of CVEs in `r1`, at its third step, with what a test changes. */
export const fixJob = (change: Partial<Job> = {}): Job =>
  job({
    id: 'fix',
    kind: 'fix',
    label: 'Fix 2 CVEs',
    state: 'running',
    finishedAt: undefined,
    steps: [
      { name: 'worktree', state: 'done' },
      { name: 'agent', state: 'running' },
    ],
    fix: { step: 3 },
    ...change,
  });

export const REPOS = [{ id: 'r1', name: 'golem' }];
export const RUNTIME = { present: true, running: true, version: '4.0.5' };
