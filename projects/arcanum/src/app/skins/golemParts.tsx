/** What the golem stats presenters of the skins share: wording, totals and the run chart. */
import { cn } from '@loom/utils';
import { Star } from 'lucide-react';
import { Link } from 'react-router';
import type { GolemAchievement, GolemStatsSummary } from '../api/client';
import { barHeight, describeWindow, formatSeconds } from '../lib/golemStats';
import { formatAgo } from '../lib/usageTracking';
import type { Spark } from './golemSections';

export const SLOWEST_TITLE = 'Slowest';
export const FAILS_TITLE = 'Fails most';
export const NOTHING_FAILED = 'Nothing failed';
export const ACHIEVEMENTS_TITLE = 'Achievements';
export const EARNED = 'earned';
export const ALL_ACHIEVEMENTS = 'See all';
export const RECENT_TITLE = 'Recent achievements';
const RECENT_LIMIT = 3;
export const MUTED_NOTE = 'text-xs text-[var(--arc-text-tertiary)]';

export function noRunsText(summary: GolemStatsSummary): string {
  return `No golem runs in the ${describeWindow(summary.days)}.`;
}

export function latestCaption(summary: GolemStatsSummary): string {
  return `gol ${summary.typicalCommand}, latest ${summary.latest.length}`;
}

export function longestCaption(summary: GolemStatsSummary): string {
  const failed = summary.latestFailed > 0 ? ` · ${summary.latestFailed} failed` : '';
  return `longest ${formatSeconds(summary.longestSeconds)}${failed}`;
}

/** The headline numbers of a summary. */
export function totals(summary: GolemStatsSummary): ReadonlyArray<{ value: string; label: string }> {
  return [
    { value: String(summary.runs), label: 'runs' },
    { value: `${summary.passRate}%`, label: 'passed' },
    { value: formatSeconds(summary.typicalSeconds), label: `typical ${summary.typicalCommand}` },
    { value: formatSeconds(summary.totalSeconds), label: 'spent running' },
  ];
}

/** One bar per recent run, as tall as it took and red when it failed. */
export function RunBars({ summary, className, barClassName }: Readonly<{ summary: GolemStatsSummary; className: string; barClassName: string }>) {
  return (
    <ul className={cn('flex items-end', className)} aria-label={`Latest gol ${summary.typicalCommand} runs`}>
      {summary.latest.map((bar) => (
        <li
          key={bar.at}
          title={`${formatSeconds(bar.seconds)} · ${bar.passed ? 'passed' : 'failed'}`}
          aria-label={`${formatSeconds(bar.seconds)}, ${bar.passed ? 'passed' : 'failed'}`}
          style={{ height: `${barHeight(bar.seconds, summary.longestSeconds)}%` }}
          className={cn('rounded-t-sm', barClassName, bar.passed ? 'bg-[var(--arc-accent-green)]/70' : 'bg-[var(--arc-accent-red)]')}
        />
      ))}
    </ul>
  );
}

/** How far along an unearned achievement is. */
export function ProgressBar({ progress, className }: Readonly<{ progress: GolemAchievement['progress']; className: string }>) {
  return (
    <span className={cn('h-1 overflow-hidden rounded-full bg-[var(--arc-bg-alt)]', className)} aria-hidden="true">
      <span className="block h-full bg-[var(--arc-accent-cyan)]" style={{ width: `${Math.round(progress * 100)}%` }} />
    </span>
  );
}

const GROUPS = [
  { id: 'runs', title: 'Runs' },
  { id: 'security', title: 'Security' },
] as const;

export interface AchievementGroup {
  id: string;
  /** Absent when the achievements are not grouped. */
  title?: string;
  achievements: ReadonlyArray<GolemAchievement>;
}

const OTHER_GROUP = { id: 'other', title: 'Other' } as const;

/**
 * The achievements by group, or all in one when golem did not work them out.
 * One of a group this does not know, from a newer golem, is still shown, last.
 */
export function achievementGroups(achievements: ReadonlyArray<GolemAchievement>): AchievementGroup[] {
  if (!achievements.some((achievement) => achievement.group)) return [{ id: 'all', achievements }];
  const known = new Set<string>(GROUPS.map((group) => group.id));
  const other = achievements.filter((a) => !a.group || !known.has(a.group));
  return [
    ...GROUPS.map(({ id, title }) => ({ id, title, achievements: achievements.filter((a) => a.group === id) })),
    { ...OTHER_GROUP, achievements: other },
  ].filter((group) => group.achievements.length > 0);
}

/** What an achievement says about itself beside its name and description. */
export function achievementState(achievement: GolemAchievement) {
  const { earned, progress, detail, tier, group } = achievement;
  return {
    /** "earned", with the tier it reached. */
    status: earned ? [EARNED, tier].filter(Boolean).join(' · ') : '',
    /** An earned tier can still be on the way to the next one. */
    hasProgress: !earned || progress < 1,
    /** Without golem, an earned achievement says only that it is. */
    detail: !earned || group ? detail : undefined,
  };
}

/**
 * The badge of an achievement, or a star when it has none. The SVG is only ever
 * the source of an image, so nothing in it can run.
 */
export function AchievementMark({ achievement, className, starClassName }: Readonly<{ achievement: GolemAchievement; className: string; starClassName: string }>) {
  if (achievement.icon) {
    return <img src={`data:image/svg+xml;charset=utf-8,${encodeURIComponent(achievement.icon)}`} alt="" className={className} />;
  }
  return <Star className={cn(className, starClassName)} fill={achievement.earned ? 'currentColor' : 'none'} aria-hidden="true" />;
}

/** A column for each value, as tall as its share of the largest and empty for 0. */
export function Sparkline({ spark }: Readonly<{ spark: Spark }>) {
  const highest = Math.max(1, ...spark.values);
  return (
    <span className="inline-flex h-4 items-end gap-px align-bottom" role="img" aria-label={`${spark.label}: ${spark.values.join(', ')}`}>
      {spark.values.map((value, index) => (
        <span
          key={index}
          className="w-1 rounded-t-sm bg-[var(--arc-accent-cyan)]"
          style={{ height: `${value > 0 ? barHeight(value, highest) : 0}%` }}
        />
      ))}
    </span>
  );
}

/** "8 of 22 earned". */
export function earnedText(achievements: ReadonlyArray<GolemAchievement>): string {
  return `${achievements.filter((achievement) => achievement.earned).length} of ${achievements.length} ${EARNED}`;
}

/**
 * What a stats board keeps of the achievements: how many are earned, and the
 * way to the Achievements destination. Nothing without a `href`, which a board
 * gets only while the aspect is on.
 */
export function AchievementsLine({ achievements, href, className }: Readonly<{ achievements: ReadonlyArray<GolemAchievement>; href?: string; className: string }>) {
  if (!href) return null;
  return (
    <p className="flex items-baseline gap-2 text-xs text-[var(--arc-text-secondary)]">
      <span className={className}>{ACHIEVEMENTS_TITLE}</span>
      <span>{earnedText(achievements)}</span>
      <Link to={href} className="text-[var(--arc-accent-cyan)] hover:underline">{ALL_ACHIEVEMENTS}</Link>
    </p>
  );
}

type DatedAchievement = GolemAchievement & { earnedAt: string };

function isDated(achievement: GolemAchievement): achievement is DatedAchievement {
  return achievement.earned && !Number.isNaN(Date.parse(achievement.earnedAt ?? ''));
}

/**
 * The latest earned achievements that say when, newest first. Those earned at
 * the same moment keep the order they came in.
 */
export function recentAchievements(achievements: ReadonlyArray<GolemAchievement>): DatedAchievement[] {
  return achievements
    .filter(isDated)
    .sort((a, b) => Date.parse(b.earnedAt) - Date.parse(a.earnedAt))
    .slice(0, RECENT_LIMIT);
}

function RecentRow({ achievement }: Readonly<{ achievement: DatedAchievement }>) {
  return (
    <li className="flex items-center gap-2">
      <AchievementMark achievement={achievement} className={achievement.icon ? 'h-6 w-6 shrink-0' : 'h-3.5 w-3.5 shrink-0'} starClassName="text-[var(--arc-accent-gold)]" />
      <span className="min-w-0 truncate font-semibold text-[var(--arc-text-primary)]">{achievement.title}</span>
      {achievement.tier && <span className="shrink-0 text-[var(--arc-accent-gold)]">{achievement.tier}</span>}
      <time dateTime={achievement.earnedAt} title={new Date(achievement.earnedAt).toLocaleString()} className="shrink-0 text-[var(--arc-text-tertiary)]">
        {formatAgo(achievement.earnedAt)}
      </time>
    </li>
  );
}

/**
 * The few achievements earned last. Nothing while not `shown`, or when no earned
 * achievement says when it was earned. {@link AchievementsLine} has the way to
 * all of them.
 */
export function RecentAchievements({ achievements, shown, className }: Readonly<{ achievements: ReadonlyArray<GolemAchievement>; shown: boolean; className: string }>) {
  const recent = recentAchievements(achievements);
  if (!shown || recent.length === 0) return null;
  return (
    <section aria-label={RECENT_TITLE} className="space-y-1.5 text-xs">
      <h4 className={className}>{RECENT_TITLE}</h4>
      <ul className="space-y-1.5">
        {recent.map((achievement) => (
          <RecentRow key={achievement.id} achievement={achievement} />
        ))}
      </ul>
    </section>
  );
}

/** "and 3 more", below a list that was cut short. */
export function moreText(more: number): string {
  return `and ${more} more`;
}
