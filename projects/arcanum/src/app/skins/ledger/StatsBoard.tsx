import { Star } from 'lucide-react';
import type { GolemAchievement, GolemStatsSummary } from '../../api/client';
import type { StatsBoardProps } from '../../components/GolemStatsPanel';
import { formatSeconds, timesLabel } from '../../lib/golemStats';
import {
  ACHIEVEMENTS_TITLE,
  EARNED,
  FAILS_TITLE,
  latestCaption,
  longestCaption,
  MUTED_NOTE,
  noRunsText,
  NOTHING_FAILED,
  ProgressBar,
  RunBars,
  SLOWEST_TITLE,
  totals,
} from '../golemParts';

const LABEL = 'text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium';
const TILE = 'rounded-sm bg-[var(--arc-bg-alt)] p-2';
const ROW = 'flex items-baseline justify-between gap-3 text-xs text-[var(--arc-text-secondary)]';
const VALUE = 'shrink-0 font-mono text-[var(--arc-text-primary)]';

function Tile({ value, label }: Readonly<{ value: string; label: string }>) {
  return (
    <div className={TILE}>
      <span className="block text-lg font-semibold leading-6 text-[var(--arc-text-primary)]">{value}</span>
      <span className="text-[11px] text-[var(--arc-text-tertiary)]">{label}</span>
    </div>
  );
}

function LatestRuns({ summary }: Readonly<{ summary: GolemStatsSummary }>) {
  if (summary.latest.length === 0) return null;
  return (
    <div>
      <span className={LABEL}>{latestCaption(summary)}</span>
      <RunBars summary={summary} className="mt-1.5 h-14 gap-1" barClassName="w-3" />
      <span className={MUTED_NOTE}>{longestCaption(summary)}</span>
    </div>
  );
}

function StepLists({ summary }: Readonly<{ summary: GolemStatsSummary }>) {
  return (
    <>
      <div>
        <span className={LABEL}>{SLOWEST_TITLE}</span>
        <ul className="mt-1 space-y-0.5">
          {summary.slowest.map((step) => (
            <li key={step.name} className={ROW}>
              <span className="truncate">{step.name}</span>
              <span className={VALUE}>{formatSeconds(step.seconds)}</span>
            </li>
          ))}
        </ul>
      </div>
      <div>
        <span className={LABEL}>{FAILS_TITLE}</span>
        {summary.failsMost.length === 0 ? (
          <p className={`mt-1 ${MUTED_NOTE}`}>{NOTHING_FAILED}</p>
        ) : (
          <ul className="mt-1 space-y-0.5">
            {summary.failsMost.map((step) => (
              <li key={step.name} className={ROW}>
                <span className="truncate">{step.name}</span>
                <span className="shrink-0 font-mono text-[var(--arc-accent-red)]">{timesLabel(step.count)}</span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </>
  );
}

function AchievementRow({ achievement }: Readonly<{ achievement: GolemAchievement }>) {
  const tone = achievement.earned ? 'text-[var(--arc-accent-gold)]' : 'text-[var(--arc-text-tertiary)]';
  return (
    <li className="flex items-center gap-2 text-xs">
      <Star className={`h-3.5 w-3.5 shrink-0 ${tone}`} fill={achievement.earned ? 'currentColor' : 'none'} aria-hidden="true" />
      <span className="shrink-0 font-semibold text-[var(--arc-text-primary)]">{achievement.title}</span>
      <span className="min-w-0 flex-1 truncate text-[var(--arc-text-tertiary)]">{achievement.description}</span>
      {achievement.earned ? (
        <span className="shrink-0 text-[var(--arc-accent-gold)]">{EARNED}</span>
      ) : (
        <>
          <ProgressBar progress={achievement.progress} className="w-16 shrink-0" />
          {achievement.detail && <span className="shrink-0 font-mono text-[var(--arc-text-secondary)]">{achievement.detail}</span>}
        </>
      )}
    </li>
  );
}

function Summary({ summary }: Readonly<{ summary: GolemStatsSummary }>) {
  if (summary.runs === 0) return <p className={MUTED_NOTE}>{noRunsText(summary)}</p>;
  return (
    <>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        {totals(summary).map((total) => (
          <Tile key={total.label} value={total.value} label={total.label} />
        ))}
      </div>
      <div className="grid gap-4 sm:grid-cols-3">
        <LatestRuns summary={summary} />
        <StepLists summary={summary} />
      </div>
    </>
  );
}

/** The Ledger golem stats: tiles, lists and one line per achievement. */
export function StatsBoard({ summary }: Readonly<StatsBoardProps>) {
  return (
    <>
      <Summary summary={summary} />
      <div>
        <span className={LABEL}>{ACHIEVEMENTS_TITLE}</span>
        <ul className="mt-1.5 space-y-1.5">
          {summary.achievements.map((achievement) => (
            <AchievementRow key={achievement.id} achievement={achievement} />
          ))}
        </ul>
      </div>
    </>
  );
}
