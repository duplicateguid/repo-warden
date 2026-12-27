/** What the Trophy case works out from the achievements, whatever draws it. */
import type { GolemAchievement, GolemTier } from '../api/client';

/** The tiers, best first. */
export const TIERS_BEST_FIRST: ReadonlyArray<GolemTier> = ['gold', 'silver', 'bronze'];

export const TIER_NAMES: Record<GolemTier, string> = { bronze: 'Bronze', silver: 'Silver', gold: 'Gold' };

export type BadgeStatus = 'earned' | 'progress' | 'locked';
export type TrophyFilter = 'all' | BadgeStatus;

export const TROPHY_FILTERS: ReadonlyArray<{ value: TrophyFilter; label: string }> = [
  { value: 'all', label: 'All' },
  { value: 'earned', label: 'Earned' },
  { value: 'progress', label: 'In progress' },
  { value: 'locked', label: 'Locked' },
];

const ALMOST_LIMIT = 3;
const PERCENT = 100;
/** Makes up for 0.29 * 100 being 28.999999999999996. */
const FLOAT_SLACK = 1e-9;

export function badgeStatus(achievement: GolemAchievement): BadgeStatus {
  if (achievement.earned) return 'earned';
  return achievement.progress > 0 ? 'progress' : 'locked';
}

/** A progress from 0 to 1 as a whole percentage, which is 0 only for none at all. */
export function percentOf(progress: number): number {
  if (progress <= 0) return 0;
  return Math.min(PERCENT, Math.max(1, Math.floor(progress * PERCENT + FLOAT_SLACK)));
}

/** The status in words: the tier, "Earned", how far along, or "Locked". */
export function statusText(achievement: GolemAchievement): string {
  switch (badgeStatus(achievement)) {
    case 'earned':
      return achievement.tier ? TIER_NAMES[achievement.tier] : 'Earned';
    case 'progress':
      return `${percentOf(achievement.progress)}%`;
    case 'locked':
      return 'Locked';
  }
}

export function hasTiers(achievement: GolemAchievement): boolean {
  return (achievement.tiers?.length ?? 0) > 0;
}

/** The first tier not reached yet; absent without tiers or at the top one. */
export function nextTier(achievement: GolemAchievement): GolemTier | undefined {
  const tiers = achievement.tiers ?? [];
  const reached = achievement.tier ? tiers.indexOf(achievement.tier) + 1 : 0;
  return tiers[reached];
}

/** Whether there is still something to earn. */
export function hasNextStep(achievement: GolemAchievement): boolean {
  return !achievement.earned || nextTier(achievement) !== undefined;
}

/**
 * What golem, or Arcanum, says about where it stands. An achievement Arcanum
 * worked out itself says only that it is earned once it is.
 */
export function nowText(achievement: GolemAchievement): string | undefined {
  return !achievement.earned || achievement.group ? achievement.detail : undefined;
}

export interface Rung {
  /** Absent for an achievement without tiers. */
  tier?: GolemTier;
  label: string;
  reached: boolean;
}

const ONCE = 'Earn it once';

/** The steps of an achievement, lowest first, and which are reached. */
export function ladder(achievement: GolemAchievement): Rung[] {
  const tiers = achievement.tiers ?? [];
  if (tiers.length === 0) return [{ label: ONCE, reached: achievement.earned }];
  const reached = achievement.tier ? tiers.indexOf(achievement.tier) : -1;
  return tiers.map((tier, index) => ({ tier, label: TIER_NAMES[tier], reached: index <= reached }));
}

export interface Completion {
  earned: number;
  total: number;
  percent: number;
}

/** How much is earned. 100% only when all of it is. */
export function completion(achievements: ReadonlyArray<GolemAchievement>): Completion {
  const earned = achievements.filter((achievement) => achievement.earned).length;
  const total = achievements.length;
  return { earned, total, percent: total > 0 ? percentOf(earned / total) : 0 };
}

/** How many achievements hold each tier now, best first; empty when none has tiers. */
export function tierCounts(achievements: ReadonlyArray<GolemAchievement>): Array<{ tier: GolemTier; count: number }> {
  if (!achievements.some(hasTiers)) return [];
  return TIERS_BEST_FIRST.map((tier) => ({ tier, count: achievements.filter((a) => a.tier === tier).length }));
}

/** Those with a step left and some way towards it, closest first. */
export function inProgress(achievements: ReadonlyArray<GolemAchievement>): GolemAchievement[] {
  return achievements
    .filter((a) => hasNextStep(a) && a.progress > 0 && a.progress < 1)
    .sort((a, b) => b.progress - a.progress);
}

/** The few closest to their next step. */
export function almostThere(achievements: ReadonlyArray<GolemAchievement>): GolemAchievement[] {
  return inProgress(achievements).slice(0, ALMOST_LIMIT);
}

export function filterAchievements(achievements: ReadonlyArray<GolemAchievement>, filter: TrophyFilter): ReadonlyArray<GolemAchievement> {
  if (filter === 'all') return achievements;
  return achievements.filter((achievement) => badgeStatus(achievement) === filter);
}

export function filterCounts(achievements: ReadonlyArray<GolemAchievement>): Record<TrophyFilter, number> {
  const count = (filter: TrophyFilter) => filterAchievements(achievements, filter).length;
  return { all: count('all'), earned: count('earned'), progress: count('progress'), locked: count('locked') };
}
