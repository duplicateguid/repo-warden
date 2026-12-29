// @vitest-environment node
import { describe, expect, it } from 'vitest';
import type { GolemAchievement, GolemTier } from '../api/client';
import {
  almostThere, badgeStatus, completion, filterAchievements, filterCounts, hasNextStep, inProgress,
  ladder, nextTier, nowText, percentOf, statusText, tierCounts,
} from './trophyCase';

const ALL_TIERS: GolemTier[] = ['bronze', 'silver', 'gold'];

function make(id: string, over: Partial<GolemAchievement> = {}): GolemAchievement {
  return { id, title: id, description: id, earned: false, progress: 0, group: 'runs', ...over };
}

const LOCKED = make('locked');
const STARTED = make('started', { progress: 0.6, detail: '3 of 5' });
const ONCE = make('once', { earned: true, progress: 1, detail: 'earned once' });
const BRONZE = make('bronze', { earned: true, progress: 0.84, tier: 'bronze', tiers: ALL_TIERS });
const GOLD = make('gold', { earned: true, progress: 1, tier: 'gold', tiers: ALL_TIERS });
const SET = [LOCKED, STARTED, ONCE, BRONZE, GOLD];
const ids = (list: ReadonlyArray<GolemAchievement>) => list.map((a) => a.id);

describe('trophy case', () => {
  it.each([
    [0, 0], [-1, 0], [0.001, 1], [0.29, 29], [0.999, 99], [1, 100], [2, 100],
  ])('says %s is %s per cent', (progress, percent) => {
    expect(percentOf(progress)).toBe(percent);
  });

  it.each([
    [LOCKED, 'locked', 'Locked'],
    [STARTED, 'progress', '60%'],
    [ONCE, 'earned', 'Earned'],
    [BRONZE, 'earned', 'Bronze'],
  ])('says the status of $id', (achievement, status, text) => {
    expect(badgeStatus(achievement)).toBe(status);
    expect(statusText(achievement)).toBe(text);
  });

  it.each([
    [LOCKED, undefined, true],
    [ONCE, undefined, false],
    [BRONZE, 'silver', true],
    [GOLD, undefined, false],
    [make('two', { tiers: ['bronze', 'silver'] }), 'bronze', true],
  ])('knows what is left of $id', (achievement, next, left) => {
    expect(nextTier(achievement)).toBe(next);
    expect(hasNextStep(achievement)).toBe(left);
  });

  it.each([
    ['an unearned one', STARTED, '3 of 5'],
    ['one golem worked out', ONCE, 'earned once'],
    ['one Arcanum worked out', { ...ONCE, group: undefined }, undefined],
    ['one saying nothing', LOCKED, undefined],
  ])('says where %s stands', (_, achievement, text) => {
    expect(nowText(achievement)).toBe(text);
  });

  it('draws the ladder of a tiered and of a single goal', () => {
    expect(ladder(BRONZE).map((rung) => [rung.label, rung.reached])).toEqual([['Bronze', true], ['Silver', false], ['Gold', false]]);
    expect(ladder({ ...BRONZE, earned: false, tier: undefined }).some((rung) => rung.reached)).toBe(false);
    expect(ladder(ONCE)).toEqual([{ label: 'Earn it once', reached: true }]);
    expect(ladder(LOCKED)).toEqual([{ label: 'Earn it once', reached: false }]);
  });

  it.each([
    ['nothing at all', [], { earned: 0, total: 0, percent: 0 }],
    ['nothing earned', [LOCKED, STARTED], { earned: 0, total: 2, percent: 0 }],
    ['everything earned', [ONCE, GOLD], { earned: 2, total: 2, percent: 100 }],
    ['some', SET, { earned: 3, total: 5, percent: 60 }],
  ])('counts completion of %s', (_, achievements, done) => {
    expect(completion(achievements)).toEqual(done);
  });

  it('counts the tiers held, and none where there are no tiers', () => {
    expect(tierCounts(SET)).toEqual([{ tier: 'gold', count: 1 }, { tier: 'silver', count: 0 }, { tier: 'bronze', count: 1 }]);
    expect(tierCounts([ONCE, LOCKED])).toEqual([]);
  });

  it('puts the closest to the next step first, at most three', () => {
    const more = [make('a', { progress: 0.1 }), make('b', { progress: 0.9 }), make('full', { progress: 1 })];
    expect(ids(inProgress([...SET, ...more]))).toEqual(['b', 'bronze', 'started', 'a']);
    expect(ids(almostThere([...SET, ...more]))).toEqual(['b', 'bronze', 'started']);
    expect(almostThere([GOLD, ONCE, LOCKED])).toEqual([]);
  });

  it.each([
    ['all', ids(SET)],
    ['earned', ['once', 'bronze', 'gold']],
    ['progress', ['started']],
    ['locked', ['locked']],
  ] as const)('filters to %s', (filter, want) => {
    expect(ids(filterAchievements(SET, filter))).toEqual(want);
  });

  it('counts each filter', () => {
    expect(filterCounts(SET)).toEqual({ all: 5, earned: 3, progress: 1, locked: 1 });
    expect(filterCounts([])).toEqual({ all: 0, earned: 0, progress: 0, locked: 0 });
  });
});
