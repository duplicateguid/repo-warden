/** What the golem stats presenters of the skins share: wording, totals and the run chart. */
import { cn } from '@loom/utils';
import type { GolemAchievement, GolemStatsSummary } from '../api/client';
import { barHeight, describeWindow, formatSeconds } from '../lib/golemStats';

export const SLOWEST_TITLE = 'Slowest';
export const FAILS_TITLE = 'Fails most';
export const NOTHING_FAILED = 'Nothing failed';
export const ACHIEVEMENTS_TITLE = 'Achievements';
export const EARNED = 'earned';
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
