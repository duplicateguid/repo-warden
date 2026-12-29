// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { achievementsHref, DEFAULT_GOLEM_DAYS, parseDays } from './achievements';

describe('achievementsHref', () => {
  it.each([
    { name: 'the default window', repo: 'repo-1', days: undefined, want: '/repo/repo-1?tab=achievements&days=30' },
    { name: 'all time', repo: 'repo-1', days: 0, want: '/repo/repo-1?tab=achievements&days=0' },
    { name: 'an id that needs escaping', repo: 'a b&c', days: 7, want: '/repo/a%20b%26c?tab=achievements&days=7' },
  ])('links to $name', ({ repo, days, want }) => {
    expect(achievementsHref(repo, days)).toBe(want);
  });
});

describe('parseDays', () => {
  it.each([
    { value: '7', want: 7 },
    { value: '0', want: 0 },
    { value: '30', want: 30 },
    { value: null, want: DEFAULT_GOLEM_DAYS },
    { value: '', want: 0 },
    { value: '12', want: DEFAULT_GOLEM_DAYS },
    { value: 'soon', want: DEFAULT_GOLEM_DAYS },
  ])('reads $value as $want', ({ value, want }) => {
    expect(parseDays(value)).toBe(want);
  });
});
