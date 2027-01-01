// @vitest-environment node
import { describe, expect, it } from 'vitest';
import type { Job } from '../../api/client';
import {
  canResumeJob,
  commandSlotsInUse,
  elapsed,
  formatDuration,
  isUnfinished,
  jobLook,
  JUST_ENDED_MS,
  justEnded,
  kindText,
  matchesFilter,
  needsYou,
  pullRequestName,
  splitJobs,
  stateText,
  targetName,
  timeText,
  unfinishedOf,
} from './jobModel';
import { ENDED, fixJob, job, REPOS, sessionJob } from './jobsFixture';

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

  const WAITING = new Set(['s1']);
  it.each([
    { what: 'a running session that waits', one: sessionJob(), want: true },
    { what: 'a session that does not wait', one: sessionJob({ session: { tool: 'claude', kind: 'work', id: 's2' } }), want: false },
    { what: 'a session without an id', one: sessionJob({ session: { tool: 'copilot', kind: 'work' } }), want: false },
    { what: 'an ended session', one: sessionJob(ENDED), want: false },
    { what: 'a command', one: job({ state: 'running' }), want: false },
  ])('needs you for $what: $want', ({ one, want }) => {
    expect(needsYou(one, WAITING)).toBe(want);
    expect(matchesFilter(one, 'needs-you', WAITING)).toBe(want);
    expect(stateText(one, WAITING) === 'needs you').toBe(want);
    expect(jobLook(one, WAITING) === 'needs-you').toBe(want);
  });

  it.each([
    { kind: 'command', agent: false, text: 'command' },
    { kind: 'cantrip', agent: false, text: 'cantrip' },
    { kind: 'session', agent: true, text: 'agent' },
    { kind: 'fix', agent: true, text: 'agent' },
  ] as const)('calls a $kind $text', ({ kind, agent, text }) => {
    expect(matchesFilter(job({ kind }), 'agent')).toBe(agent);
    expect(kindText(job({ kind }))).toBe(text);
  });

  it.each([
    { state: 'done', look: 'done', text: 'ended' },
    // How most of them end: the user ends them.
    { state: 'cancelled', look: 'done', text: 'ended' },
    { state: 'failed', look: 'failed', text: 'failed' },
    { state: 'interrupted', look: 'interrupted', text: 'interrupted' },
    { state: 'running', look: 'running', text: 'running' },
  ] as const)('reads a $state session as $text', ({ state, look, text }) => {
    const one = sessionJob({ state });
    expect(jobLook(one)).toBe(look);
    expect(stateText(one)).toBe(text);
  });

  const PR = 'https://github.com/o/r/pull/88';
  it.each<{ change: Partial<Job>; want: string }>([
    { change: {}, want: 'step 3 of 6: agent' },
    { change: { state: 'queued', steps: [], fix: undefined }, want: 'queued' },
    { change: { state: 'running', steps: [] }, want: 'running' },
    { change: { state: 'failed' }, want: 'failed at step 3: agent' },
    { change: { state: 'failed', steps: [], exitCode: 1 }, want: 'failed · exit 1' },
    { change: { ...ENDED, fix: { step: 6, prUrl: PR } }, want: 'draft PR 88' },
    { change: ENDED, want: 'done · nothing changed' },
    { change: { state: 'cancelled' }, want: 'cancelled' },
  ])('reads a fix as $want', ({ change, want }) => {
    expect(stateText(fixJob(change))).toBe(want);
  });

  it.each([
    { url: PR, want: 'PR 88' },
    { url: `${PR}/`, want: 'PR 88' },
    { url: 'https://example.com/changes', want: 'pull request' },
  ])('names $url $want', ({ url, want }) => {
    expect(pullRequestName(url)).toBe(want);
  });

  const ended = sessionJob(ENDED);
  it.each([
    { what: 'an ended session of Claude', one: ended, jobs: [ended], want: true },
    { what: 'a running one', one: sessionJob(), jobs: [], want: false },
    { what: 'one of Copilot', one: sessionJob({ ...ENDED, session: { tool: 'copilot', kind: 'work', id: 's1' } }), jobs: [], want: false },
    { what: 'one without an id', one: sessionJob({ ...ENDED, session: { tool: 'claude', kind: 'work' } }), jobs: [], want: false },
    { what: 'one that another job runs again', one: ended, jobs: [sessionJob({ id: 'again' }), ended], want: false },
    { what: 'one whose other job has ended too', one: ended, jobs: [sessionJob({ ...ENDED, id: 'again' }), ended], want: true },
    { what: 'a command', one: job(), jobs: [], want: false },
  ])('can resume $what: $want', ({ one, jobs, want }) => {
    expect(canResumeJob(one, jobs)).toBe(want);
  });

  it('counts the jobs of a kind that have not ended', () => {
    const jobs = [sessionJob(), sessionJob({ state: 'queued' }), ended, fixJob()];
    expect(unfinishedOf(jobs, 'session')).toBe(2);
    expect(unfinishedOf(jobs, 'fix')).toBe(1);
  });
});
