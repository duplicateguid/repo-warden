// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  familiarsLink,
  parseFamiliarsParams,
  withFamiliarsParams,
  type FamiliarsFilters,
  type FamiliarsLinkFields,
} from './familiarsLink';

const NONE: FamiliarsFilters = { tab: 'sessions', state: null, repo: null, group: 'lineage', q: '', row: null, kind: null, sel: null, file: null, ignored: false, proposal: null, show: 'all', job: null };
const parse = (url: string) => parseFamiliarsParams(new URL(url, 'http://localhost').searchParams);

describe('familiarsLink', () => {
  it.each<{ fields: FamiliarsLinkFields; want: string }>([
    { fields: {}, want: '/familiars' },
    { fields: { state: 'needs-you' }, want: '/familiars?state=needs-you' },
    { fields: { repo: 'repo-kite' }, want: '/familiars?repo=repo-kite' },
    { fields: { group: 'state' }, want: '/familiars?group=state' },
    { fields: { group: 'lineage', q: '', row: null }, want: '/familiars' },
    { fields: { tab: 'sessions' }, want: '/familiars' },
    { fields: { tab: 'instructions' }, want: '/familiars?tab=instructions' },
    { fields: { tab: 'jobs' }, want: '/familiars?tab=jobs' },
    { fields: { tab: 'jobs', show: 'all', job: 'j1' }, want: '/familiars?tab=jobs&job=j1' },
    { fields: { kind: 'wrong_tool' }, want: '/familiars?kind=wrong_tool' },
    { fields: { tab: 'instructions', sel: 'repo-kite', file: 'f1' }, want: '/familiars?tab=instructions&sel=repo-kite&file=f1' },
    { fields: { tab: 'instructions', ignored: true }, want: '/familiars?tab=instructions&ignored=1' },
    { fields: { tab: 'instructions', ignored: false }, want: '/familiars?tab=instructions' },
    { fields: { q: 'paper kite & co' }, want: '/familiars?q=paper+kite+%26+co' },
  ])('builds $want', ({ fields, want }) => {
    expect(familiarsLink(fields)).toBe(want);
  });

  it.each<FamiliarsLinkFields>([
    { tab: 'instructions' },
    { state: 'parked' },
    { repo: 'repo-kite' },
    { group: 'repo' },
    { q: 'a b#c?d' },
    { row: 'repo-kite:/srv/demo/paper kite#session' },
    { state: 'landed', repo: 'r', group: 'origin', q: 'x', row: 'y' },
    { tab: 'instructions', kind: 'drift', sel: 's', file: 'f' },
    { tab: 'jobs', show: 'failed', job: 'j1' },
    { tab: 'instructions', ignored: true, proposal: 'p1' },
  ])('round-trips $tab $state $repo $group $q $row', (fields) => {
    expect(parse(familiarsLink(fields))).toEqual({ ...NONE, ...fields });
  });

  it.each(['state', 'repo', 'origin', 'lineage'] as const)('reads an explicit group=%s', (group) => {
    expect(parse(`/familiars?group=${group}`).group).toBe(group);
  });

  it('ignores unknown values and parameters, in any order', () => {
    expect(parse('/familiars?tab=runes&group=colour&extra=1&state=bogus&repo=&row=&kind=size&sel=&file=&ignored=yes&proposal=')).toEqual(NONE);
  });

  it('keeps the fields and parameters it is not given', () => {
    const next = withFamiliarsParams(new URLSearchParams('state=parked&extra=1&q=x'), { q: '', repo: 'r' });
    expect(next.toString()).toBe('state=parked&extra=1&repo=r');
  });
});
