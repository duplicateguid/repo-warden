import { describe, expect, it } from 'vitest';
import type { Job } from '../../api/client';
import { AGENT_AT_WORK_REASON, agentRepos, atWorkReason, isShorteningIn } from './agentAtWork';
import { lastEndedSessions } from './endedSessions';
import { agentSessionFixture, passFixture } from './passFixtures';
import { TABLE_REPORT } from './tableFixture';

describe('agentRepos', () => {
  it.each([
    { what: 'no session', session: null, want: ['busy'] },
    { what: 'one just started', session: agentSessionFixture(), want: ['busy', 'kite'] },
    { what: 'one the server names too', session: agentSessionFixture({ repoId: 'busy' }), want: ['busy'] },
    { what: 'one that is over', session: agentSessionFixture({ ended: true }), want: ['busy'] },
  ])('with $what is $want', ({ session, want }) => {
    expect(agentRepos(['busy'], session)).toEqual(want);
  });
});

describe('atWorkReason', () => {
  it.each([
    { placed: { repoId: 'kite' }, want: AGENT_AT_WORK_REASON },
    { placed: { repoId: '', realRepoId: 'kite' }, want: AGENT_AT_WORK_REASON },
    { placed: { repoId: 'busy', realRepoId: '' }, want: '' },
  ])('for $placed is "$want"', ({ placed, want }) => {
    expect(atWorkReason(['kite'], placed)).toBe(want);
  });
});

describe('isShorteningIn', () => {
  const files = TABLE_REPORT.files.map((file) => (file.id === 'main' ? { ...file, realRepoId: 'anvil' } : file));
  it.each([
    { what: 'no pass', pass: null, repoId: 'kite', want: false },
    { what: 'a pass on its file', pass: passFixture({ fileId: 'kite-main', repoId: 'kite' }), repoId: 'kite', want: true },
    { what: 'a pass that ended', pass: passFixture({ repoId: 'kite', status: 'failed' }), repoId: 'kite', want: false },
    { what: 'a pass elsewhere', pass: passFixture({ repoId: 'busy' }), repoId: 'kite', want: false },
    { what: 'a pass on a file linked into it', pass: passFixture(), repoId: 'anvil', want: true },
  ])('with $what is $want', ({ pass, repoId, want }) => {
    expect(isShorteningIn({ ...TABLE_REPORT, files }, pass, repoId)).toBe(want);
  });
});

describe('lastEndedSessions', () => {
  const job = (id: string, fields: Partial<Job> = {}): Job => ({
    id,
    kind: 'session',
    repoId: 'kite',
    label: '',
    state: 'done',
    steps: [],
    createdAt: '2026-01-01T00:00:00Z',
    finishedAt: '2026-01-01T01:00:00Z',
    ...fields,
  });

  it('has the one that ended last in each repository', () => {
    const last = job('last', { finishedAt: '2026-01-01T02:00:00Z' });
    const other = job('other', { repoId: 'busy', state: 'failed', exitCode: 1 });
    expect([...lastEndedSessions([job('first'), last, other])]).toEqual([
      ['kite', last],
      ['busy', other],
    ]);
  });

  it.each([
    { what: 'runs', fields: { state: 'running', finishedAt: undefined } },
    { what: 'is no session', fields: { kind: 'command' } },
    { what: 'is in no repository', fields: { repoId: undefined } },
    { what: 'never started its agent', fields: { state: 'failed' } },
  ] as const)('leaves out one that $what', ({ fields }) => {
    expect(lastEndedSessions([job('a', fields)]).size).toBe(0);
  });
});
