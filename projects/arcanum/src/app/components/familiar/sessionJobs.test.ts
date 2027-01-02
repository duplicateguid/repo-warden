import { describe, expect, it } from 'vitest';
import type { Familiar, FamiliarsResponse, Job, Session } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { ENDED, job, REPOS, sessionJob } from '../jobs/jobsFixture';
import { waitingSessions, withSessionJobs } from './sessionJobs';

const session = (id: string, status: Session['status'] = 'busy'): Session => ({ ...FIXTURE_FAMILIARS.rows[0].session!, id, status });
const row = (id: string, fields: Partial<Familiar> = {}): Familiar => ({ id, state: 'active', origin: 'claude-cli', repoId: 'r1', ...fields });
const data = (rows: Familiar[] = [], unattached: Familiar[] = []): FamiliarsResponse => ({ ...FIXTURE_FAMILIARS, available: false, rows, unattached });
const jobOf = (rows: ReadonlyArray<Familiar>) => rows.map(({ id, job: its }) => [id, its?.id]);

describe('waitingSessions', () => {
  it('has the sessions that wait, in a repository or not', () => {
    const rows = [row('a', { session: session('s1', 'waiting') }), row('b', { session: session('s2') }), row('c')];
    expect([...waitingSessions(data(rows, [row('d', { session: session('s3', 'waiting') })]))]).toEqual(['s1', 's3']);
    expect(waitingSessions(null).size).toBe(0);
  });
});

describe('withSessionJobs', () => {
  it('changes nothing without a session job', () => {
    const before = data([row('a')]);
    expect(withSessionJobs(before, [job()], REPOS)).toBe(before);
  });

  it('puts the job on the row of its live session, and adds no second row', () => {
    const merged = withSessionJobs(data([row('a', { session: session('s1') }), row('b')]), [sessionJob()], REPOS);
    expect(jobOf(merged.rows)).toEqual([['a', 'ses'], ['b', undefined]]);
    expect(merged.unattached).toEqual([]);
    expect(merged.available).toBe(false);
  });

  it('leaves the row of a live session whose job has ended: it was resumed elsewhere', () => {
    const merged = withSessionJobs(data([row('a', { session: session('s1') })]), [sessionJob(ENDED)], REPOS);
    expect(jobOf(merged.rows)).toEqual([['a', undefined]]);
  });

  it.each([
    { what: 'that runs', change: {}, state: 'active', stateSince: '2026-01-01T10:00:00Z', origin: 'claude-cli' },
    { what: 'that waits for a slot', change: { state: 'queued', startedAt: undefined, createdAt: '2026-01-01T09:00:00Z' }, state: 'active', stateSince: '2026-01-01T09:00:00Z', origin: 'claude-cli' },
    { what: 'that has ended', change: ENDED, state: 'parked', stateSince: ENDED.finishedAt, origin: 'claude-cli' },
    { what: 'of Copilot', change: { session: { tool: 'copilot', kind: 'work' } }, state: 'active', stateSince: '2026-01-01T10:00:00Z', origin: 'unknown' },
  ] as const)('gives a session $what and is not listed a row in its repository', ({ change, state, stateSince, origin }) => {
    const one = sessionJob(change as Partial<Job>);
    const merged = withSessionJobs(data(), [one], REPOS);
    const key = one.session?.id ?? one.id;
    expect(merged.rows).toEqual([{ id: `job:${key}`, repoId: 'r1', repoName: 'golem', job: one, state, stateSince, origin }]);
    expect(merged.available).toBe(true);
  });

  it('puts a session in no tracked repository among the unattached', () => {
    const merged = withSessionJobs(data(), [sessionJob({ repoId: 'gone' })], REPOS);
    expect(merged.rows).toEqual([]);
    expect(merged.unattached).toMatchObject([{ id: 'job:s1', repoId: undefined }]);
  });

  it('has one row for a session that was resumed, with its last job', () => {
    const merged = withSessionJobs(data(), [sessionJob({ id: 'again' }), sessionJob(ENDED)], REPOS);
    expect(jobOf(merged.rows)).toEqual([['job:s1', 'again']]);
  });

  it('keeps the most urgent rows first', () => {
    const rows = [row('waits', { state: 'needs-you' }), row('parked', { state: 'parked' })];
    const merged = withSessionJobs(data(rows), [sessionJob()], REPOS);
    expect(merged.rows.map(({ id }) => id)).toEqual(['waits', 'job:s1', 'parked']);
  });
});
