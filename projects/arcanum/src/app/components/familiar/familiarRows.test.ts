// @vitest-environment node
import { describe, expect, it } from 'vitest';
import type { Familiar } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import {
  familiarGroups,
  familiarLocation,
  familiarName,
  familiarPath,
  familiarReason,
  isDesktopSession,
  isPrunable,
  matchesFamiliar,
  mostUrgentRow,
  UNATTACHED_HINT,
  worktreeLabel,
} from './familiarRows';

const { rows, unattached } = FIXTURE_FAMILIARS;
const [waiting, , , atRisk, parked] = rows;
const detached = { ...parked, worktree: { ...parked.worktree!, branch: '' } };
const bare: Familiar = { id: 'x', state: 'parked', origin: 'user' };

describe('row wording', () => {
  it.each([
    { row: waiting, name: 'Choose a default theme', location: 'feat/theme-picker', reason: 'Waiting for permission to run a command' },
    { row: atRisk, name: 'spike/offline-cache', location: atRisk.worktree!.path, reason: '3 uncommitted changes' },
    { row: detached, name: 'lantern-retries', location: '/srv/demo/lantern-retries', reason: '2 unpushed commits' },
    { row: unattached[0], name: 'Sketch a logo', location: '/srv/demo/scratch', reason: 'The session is working' },
    { row: { ...unattached[0], session: { ...unattached[0].session!, name: '' } }, name: 'scratch', location: '/srv/demo/scratch', reason: 'The session is working' },
    { row: { ...atRisk, worktree: { ...atRisk.worktree!, uncommittedChanges: 1 } }, name: 'spike/offline-cache', location: atRisk.worktree!.path, reason: '1 uncommitted change' },
    { row: bare, name: '—', location: undefined, reason: '—' },
  ])('words $name', ({ row, name, location, reason }) => {
    expect(familiarName(row)).toBe(name);
    expect(familiarLocation(row)).toBe(location);
    expect(familiarReason(row)).toBe(reason);
  });

  it.each([
    { status: 'idle' as const, waitingFor: undefined, reason: 'The session is idle' },
    { status: 'waiting' as const, waitingFor: undefined, reason: 'Waiting for you' },
  ])('says $reason of a $status session', ({ status, waitingFor, reason }) => {
    expect(familiarReason({ ...waiting, session: { ...waiting.session!, status, waitingFor } })).toBe(reason);
  });

  it('takes the worktree as the row directory, and else the session', () => {
    expect(familiarPath(atRisk)).toBe(atRisk.worktree!.path);
    expect(familiarPath(unattached[0])).toBe('/srv/demo/scratch');
    expect(familiarPath(bare)).toBeUndefined();
  });
});

describe('the reason of a worktree without a session', () => {
  const clean = { ...parked, worktree: { ...parked.worktree!, uncommittedChanges: 0, ahead: 0 }, pr: undefined };
  const openPR = { number: 4, url: 'https://example.invalid/4', state: 'OPEN', isDraft: false };
  const withWorktree = (over: Partial<NonNullable<Familiar['worktree']>>) => ({ ...clean, worktree: { ...clean.worktree, ...over } });

  it.each([
    { row: { ...clean, nothingToLose: true }, reason: 'Nothing to lose' },
    { row: { ...clean, nothingToLose: true, pr: openPR }, reason: 'Nothing to lose · PR open' },
    { row: { ...clean, nothingToLose: true, pr: { ...openPR, state: 'CLOSED' } }, reason: 'Nothing to lose' },
    { row: withWorktree({ ahead: 1 }), reason: '1 unpushed commit' },
    { row: { ...withWorktree({ ahead: 2 }), state: 'at-risk' as const }, reason: '2 unpushed commits' },
    { row: { ...withWorktree({ ahead: 2 }), state: 'landed' as const }, reason: 'Already in the default branch' },
    { row: { ...clean, state: 'orphaned' as const }, reason: 'Its remote branch was deleted' },
    { row: withWorktree({ prunable: true }), reason: 'Its directory is gone or no longer a worktree' },
    { row: withWorktree({ ahead: 2, uncommittedChanges: 3 }), reason: '3 uncommitted changes' },
    { row: withWorktree({ status: 'conflict' }), reason: 'It has conflicts' },
    { row: withWorktree({ fresh: true }), reason: 'No commits yet' },
    { row: { ...withWorktree({ fresh: true }), nothingToLose: true }, reason: 'No commits yet' },
    { row: withWorktree({ hasUpstream: true }), reason: 'Not merged yet' },
    { row: withWorktree({ hasUpstream: false }), reason: 'Its branch has no upstream' },
  ])('says $reason', ({ row, reason }) => {
    expect(familiarReason(row)).toBe(reason);
  });
});

describe('isDesktopSession', () => {
  it.each([
    { origin: 'claude-desktop' as const, hostSessionId: undefined, want: true },
    { origin: 'claude' as const, hostSessionId: 'local_a', want: true },
    { origin: 'claude-cli' as const, hostSessionId: undefined, want: false },
    { origin: 'unknown' as const, hostSessionId: undefined, want: false },
  ])('is $want for $origin with id $hostSessionId', ({ origin, hostSessionId, want }) => {
    expect(isDesktopSession({ origin, hostSessionId })).toBe(want);
  });
});

describe('mostUrgentRow', () => {
  const since = (id: string, state: Familiar['state'], stateSince?: string): Familiar => ({ id, state, stateSince, origin: 'user' });

  it.each([
    { what: 'by state first', given: [since('a', 'parked', '2026-01-01T00:00:00Z'), since('b', 'active')], want: 'b' },
    { what: 'then the longest in it', given: [since('a', 'active', '2026-01-02T00:00:00Z'), since('b', 'active', '2026-01-01T00:00:00Z')], want: 'b' },
    { what: 'a row without a time last', given: [since('a', 'active'), since('b', 'active', '2026-01-01T00:00:00Z')], want: 'b' },
    { what: 'the first of equals', given: [since('a', 'active'), since('b', 'active')], want: 'a' },
    { what: 'nothing of no rows', given: [], want: undefined },
  ])('takes $what', ({ given, want }) => {
    expect(mostUrgentRow(given)?.id).toBe(want);
  });
});

describe('matchesFamiliar', () => {
  it.each([
    ['', true],
    ['  THEME ', true],
    ['lantern-service', true],
    ['feat/', true],
    ['nothing-like-it', false],
  ])('matches %j: %s', (query, want) => {
    expect(matchesFamiliar(waiting, query)).toBe(want);
  });
});

describe('familiarGroups', () => {
  it.each([
    { groupBy: 'state' as const, names: ['Needs you', 'Active', 'Resting', 'At risk', 'Parked', 'Landed', 'Orphaned', 'Unattached'] },
    { groupBy: 'repo' as const, names: ['lantern-service', 'paper-kite', 'Unattached'] },
    { groupBy: 'origin' as const, names: ['Claude desktop', 'Claude CLI', 'Claude', 'You', 'Unattached'] },
  ])('groups by $groupBy with unattached last', ({ groupBy, names }) => {
    const groups = familiarGroups(rows, unattached, groupBy);
    expect(groups.map((g) => g.name)).toEqual(names);
    expect(groups.flatMap((g) => g.rows)).toHaveLength(rows.length + unattached.length);
  });

  it('tells two repositories of one name apart and leaves no empty unattached group', () => {
    const twins = [waiting, { ...parked, repoId: 'repo-other' }];
    expect(familiarGroups(twins, [], 'repo').map((g) => [g.name, g.repoId, g.repoName])).toEqual([
      ['lantern-service', 'repo-lantern', 'lantern-service'],
      ['lantern-service (repo-other)', 'repo-other', 'lantern-service'],
    ]);
  });

  it('says what the unattached group holds', () => {
    expect(familiarGroups(rows, unattached, 'state').at(-1)?.title).toBe(UNATTACHED_HINT);
  });
});

describe('isPrunable', () => {
  const [, , , , , landed, orphaned] = rows;

  it.each([
    { what: 'a landed worktree', row: landed, want: true },
    { what: 'an orphaned worktree', row: orphaned, want: true },
    { what: 'a parked worktree', row: parked, want: false },
    { what: 'a locked landed worktree the prune keeps', row: { ...landed, cleanup: { wouldRemove: false, keptReason: 'it is locked' } }, want: false },
    { what: 'a row the server says nothing of', row: { ...landed, cleanup: undefined }, want: false },
    { what: 'a landed worktree with a live session', row: { ...landed, session: waiting.session }, want: false },
    { what: 'a row without a worktree', row: { ...bare, state: 'landed' as const }, want: false },
  ])('is $want for $what', ({ row, want }) => {
    expect(isPrunable(row)).toBe(want);
  });
});

describe('worktreeLabel', () => {
  it.each([
    { wt: { branch: 'feat/tail', detached: false, head: 'abc1234' }, want: 'feat/tail' },
    { wt: { branch: '', detached: true, head: 'abc1234' }, want: 'detached @ abc1234' },
    { wt: { branch: '', detached: false, head: 'abc1234' }, want: 'abc1234' },
    { wt: { branch: '', detached: false, head: '' }, want: '(unknown)' },
  ])('labels $want', ({ wt, want }) => {
    expect(worktreeLabel(wt)).toBe(want);
  });
});
