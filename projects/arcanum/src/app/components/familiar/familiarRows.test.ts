import { describe, expect, it } from 'vitest';
import type { Familiar } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { familiarGroups, familiarLocation, familiarName, familiarStateDetail, isPrunable, matchesFamiliar, UNATTACHED_HINT } from './familiarRows';

const { rows, unattached } = FIXTURE_FAMILIARS;
const [waiting, , , atRisk, parked] = rows;
const detached = { ...parked, worktree: { ...parked.worktree!, branch: '' } };
const bare: Familiar = { id: 'x', state: 'parked', origin: 'user' };

describe('row wording', () => {
  it.each([
    { row: waiting, name: 'Choose a default theme', location: 'feat/theme-picker', detail: 'Waiting for permission to run a command' },
    { row: atRisk, name: 'spike/offline-cache', location: atRisk.worktree!.path, detail: '3 uncommitted changes' },
    { row: detached, name: 'lantern-retries', location: '/srv/demo/lantern-retries', detail: '2 unpushed commits' },
    { row: unattached[0], name: 'Sketch a logo', location: '/srv/demo/scratch', detail: 'Claude desktop' },
    { row: { ...unattached[0], session: { ...unattached[0].session!, name: '' } }, name: 'scratch', location: '/srv/demo/scratch', detail: 'Claude desktop' },
    { row: { ...atRisk, worktree: { ...atRisk.worktree!, uncommittedChanges: 1 } }, name: 'spike/offline-cache', location: atRisk.worktree!.path, detail: '1 uncommitted change' },
    { row: bare, name: '—', location: undefined, detail: 'You' },
  ])('words $name', ({ row, name, location, detail }) => {
    expect(familiarName(row)).toBe(name);
    expect(familiarLocation(row)).toBe(location);
    expect(familiarStateDetail(row)).toBe(detail);
  });
});

describe('parked wording', () => {
  const clean = { ...parked, worktree: { ...parked.worktree!, uncommittedChanges: 0, ahead: 0 }, pr: undefined };
  const openPR = { number: 4, url: 'https://example.invalid/4', state: 'OPEN', isDraft: false };
  const ahead = (count: number) => ({ ...clean, worktree: { ...clean.worktree, ahead: count } });

  it.each([
    { row: { ...clean, nothingToLose: true }, detail: 'Nothing to lose' },
    { row: { ...clean, nothingToLose: true, pr: openPR }, detail: 'Nothing to lose · PR open' },
    { row: { ...clean, nothingToLose: true, pr: { ...openPR, state: 'CLOSED' } }, detail: 'Nothing to lose' },
    { row: ahead(1), detail: '1 unpushed commit' },
    { row: { ...ahead(2), state: 'at-risk' as const }, detail: '2 unpushed commits' },
    { row: { ...ahead(2), state: 'landed' as const }, detail: 'You' },
    { row: { ...ahead(2), worktree: { ...clean.worktree, ahead: 2, uncommittedChanges: 3 } }, detail: '3 uncommitted changes' },
  ])('says $detail', ({ row, detail }) => {
    expect(familiarStateDetail({ ...row, origin: 'user' })).toBe(detail);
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
    { what: 'a landed worktree with a live session', row: { ...landed, session: waiting.session }, want: false },
    { what: 'a row without a worktree', row: { ...bare, state: 'landed' as const }, want: false },
  ])('is $want for $what', ({ row, want }) => {
    expect(isPrunable(row)).toBe(want);
  });
});
