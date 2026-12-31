// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  commandSlotsInUse,
  elapsed,
  formatDuration,
  isUnfinished,
  JUST_ENDED_MS,
  justEnded,
  matchesFilter,
  splitJobs,
  stateText,
  targetName,
  timeText,
} from './jobModel';
import { job, REPOS } from './jobsFixture';

const END = Date.parse('2026-01-01T10:03:10Z');
const unfinished = { finishedAt: undefined } as const;

describe('jobModel', () => {
  it.each([
    { state: 'queued', unfinished: true, running: true, failed: false },
    { state: 'running', unfinished: true, running: true, failed: false },
    { state: 'done', unfinished: false, running: false, failed: false },
    { state: 'failed', unfinished: false, running: false, failed: true },
    { state: 'cancelled', unfinished: false, running: false, failed: false },
    { state: 'interrupted', unfinished: false, running: false, failed: true },
  ] as const)('files a $state job', ({ state, ...want }) => {
    const one = job({ state });
    expect(isUnfinished(one)).toBe(want.unfinished);
    expect(matchesFilter(one, 'running')).toBe(want.running);
    expect(matchesFilter(one, 'failed')).toBe(want.failed);
    expect(matchesFilter(one, 'all')).toBe(true);
  });

  it('splits the unfinished from the finished, the last ended first', () => {
    const early = job({ id: 'early', finishedAt: '2026-01-01T09:00:00Z' });
    const late = job({ id: 'late' });
    const noEnd = job({ id: 'none', ...unfinished, createdAt: '2025-01-01T00:00:00Z' });
    const now = job({ id: 'now', state: 'running', ...unfinished });
    const { running, recent } = splitJobs([noEnd, early, now, late]);
    expect(running.map((j) => j.id)).toEqual(['now']);
    expect(recent.map((j) => j.id)).toEqual(['late', 'early', 'none']);
  });

  it.each([
    { after: 0, state: 'done', want: true },
    { after: JUST_ENDED_MS - 1, state: 'done', want: true },
    { after: JUST_ENDED_MS, state: 'done', want: false },
    { after: 0, state: 'running', want: false },
  ] as const)('$state just ended $after ms after its end: $want', ({ after, state, want }) => {
    expect(justEnded(job({ state }), END + after)).toBe(want);
  });

  it('counts the running commands and cantrips as using slots', () => {
    const jobs = [
      job({ state: 'running' }),
      job({ state: 'running', kind: 'cantrip' }),
      job({ state: 'running', kind: 'agent' as never }),
      job({ state: 'queued' }),
    ];
    expect(commandSlotsInUse(jobs)).toBe(2);
  });

  const steps = [
    { name: 'worktree', state: 'done' as const },
    { name: 'agent', state: 'running' as const },
  ];
  it.each([
    { change: { state: 'running' as const }, want: 'running' },
    { change: { state: 'running' as const, steps }, want: 'step 2 of 2: agent' },
    { change: { state: 'running' as const, steps: [steps[0]] }, want: 'running' },
    { change: { state: 'failed' as const }, want: 'failed' },
    { change: { state: 'failed' as const, exitCode: 2 }, want: 'failed · exit 2' },
    { change: { state: 'interrupted' as const }, want: 'interrupted' },
  ])('reads the state as $want', ({ change, want }) => {
    expect(stateText(job(change))).toBe(want);
  });

  it.each([
    [-5, '0:00'],
    [14_000, '0:14'],
    [760_000, '12:40'],
    [3_723_000, '1:02:03'],
  ])('formats %d ms as %s', (ms, want) => {
    expect(formatDuration(ms)).toBe(want);
  });

  it('times a job from its start, or from its making while it waits', () => {
    expect(elapsed(job(), 0)).toBe('3:10');
    expect(elapsed(job({ state: 'queued', startedAt: undefined, ...unfinished }), END)).toBe('3:10');
    expect(timeText(job({ state: 'running', ...unfinished }), END)).toBe('3:10');
    expect(timeText(job(), END)).toMatch(/^3:10 · .+/);
  });

  it.each([
    { repoId: 'r1', want: 'golem' },
    { repoId: 'other', want: 'other' },
    { repoId: undefined, want: '—' },
  ])('names the target of $repoId as $want', ({ repoId, want }) => {
    expect(targetName(job({ repoId }), REPOS)).toBe(want);
  });
});
