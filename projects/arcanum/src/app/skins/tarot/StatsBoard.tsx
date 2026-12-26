/**
 * The Tarot golem stats: the summary as a card with the run chart in its arch,
 * the slow and failing steps as paper tables, and each achievement as a card.
 * It takes the same props as the Ledger board and fetches nothing.
 */
import { Star } from 'lucide-react';
import type { GolemAchievement, GolemStatsSummary } from '../../api/client';
import type { StatsBoardProps } from '../../components/GolemStatsPanel';
import { describeWindow, formatSeconds, timesLabel } from '../../lib/golemStats';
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
import { CARD_FONT } from '../primitives/cardParts';
import { DataTable, type DataColumn } from '../primitives/DataTable';
import { EntityCard } from '../primitives/EntityCard';
import { Surface } from '../primitives/Surface';
import { SurfaceHeader } from '../primitives/SurfaceHeader';

const SUMMARY_NAME = 'Golem runs';
const SMALL_TEXT = 'text-[11px] text-[var(--arc-text-muted)]';

type Step = GolemStatsSummary['slowest'][number];
type Failure = GolemStatsSummary['failsMost'][number];

const STEP_COLUMN = { id: 'step', header: 'Step', grow: true } as const;

const SLOWEST_COLUMNS: DataColumn<Step>[] = [
  { ...STEP_COLUMN, cell: (step) => step.name },
  { id: 'time', header: 'Time', numeric: true, cell: (step) => formatSeconds(step.seconds) },
];

const FAILS_COLUMNS: DataColumn<Failure>[] = [
  { ...STEP_COLUMN, cell: (step) => step.name },
  { id: 'failed', header: 'Failed', numeric: true, cell: (step) => <span className="text-[var(--arc-accent-red)]">{timesLabel(step.count)}</span> },
];

function SummaryCard({ summary }: Readonly<{ summary: GolemStatsSummary }>) {
  const hasRuns = summary.latest.length > 0;
  return (
    <EntityCard
      name={SUMMARY_NAME}
      kind={describeWindow(summary.days)}
      sigil={SUMMARY_NAME}
      art={hasRuns ? <RunBars summary={summary} className="h-20 w-28 gap-px self-end mb-3" barClassName="min-w-0 flex-1" /> : undefined}
    >
      {hasRuns && (
        <div className={SMALL_TEXT}>
          <p>{latestCaption(summary)}</p>
          <p>{longestCaption(summary)}</p>
        </div>
      )}
      <dl className="grid w-full grid-cols-2 gap-2">
        {totals(summary).map((total) => (
          <div key={total.label} className="flex flex-col-reverse">
            <dt className={SMALL_TEXT}>{total.label}</dt>
            <dd className={`${CARD_FONT} text-lg leading-6 text-[var(--arc-text-primary)]`}>{total.value}</dd>
          </div>
        ))}
      </dl>
    </EntityCard>
  );
}

function StepTables({ summary }: Readonly<{ summary: GolemStatsSummary }>) {
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <Surface aria-label={SLOWEST_TITLE}>
        <SurfaceHeader level={3} title={SLOWEST_TITLE} />
        <DataTable label={SLOWEST_TITLE} columns={SLOWEST_COLUMNS} rows={summary.slowest} rowKey={(step) => step.name} />
      </Surface>
      <Surface aria-label={FAILS_TITLE}>
        <SurfaceHeader level={3} title={FAILS_TITLE} />
        <DataTable label={FAILS_TITLE} columns={FAILS_COLUMNS} rows={summary.failsMost} rowKey={(step) => step.name} empty={NOTHING_FAILED} />
      </Surface>
    </div>
  );
}

function Summary({ summary }: Readonly<{ summary: GolemStatsSummary }>) {
  if (summary.runs === 0) return <p className={MUTED_NOTE}>{noRunsText(summary)}</p>;
  return (
    <div className="grid items-start gap-3 sm:grid-cols-[minmax(14rem,18rem)_minmax(0,1fr)]">
      <SummaryCard summary={summary} />
      <StepTables summary={summary} />
    </div>
  );
}

function AchievementProgress({ achievement }: Readonly<{ achievement: GolemAchievement }>) {
  if (achievement.earned) return <p className="text-xs font-semibold text-[var(--arc-accent-gold)]">{EARNED}</p>;
  return (
    <div className="flex w-full flex-col items-center gap-1">
      <ProgressBar progress={achievement.progress} className="block w-3/4 border border-[var(--arc-border)]" />
      {achievement.detail && <span className="font-mono text-xs text-[var(--arc-text-secondary)]">{achievement.detail}</span>}
    </div>
  );
}

function AchievementCard({ achievement }: Readonly<{ achievement: GolemAchievement }>) {
  const tone = achievement.earned ? 'text-[var(--arc-accent-gold)]' : 'text-[var(--arc-text-primary)] opacity-40';
  return (
    <EntityCard
      className="min-h-0"
      name={achievement.title}
      nameTitle={achievement.title}
      art={<Star className={`h-16 w-16 ${tone}`} fill={achievement.earned ? 'currentColor' : 'none'} aria-hidden="true" />}
    >
      <p className="text-xs text-[var(--arc-text-muted)]">{achievement.description}</p>
      <div className="mt-auto flex w-full flex-col items-center">
        <AchievementProgress achievement={achievement} />
      </div>
    </EntityCard>
  );
}

export function StatsBoard({ summary }: Readonly<StatsBoardProps>) {
  return (
    <>
      <Summary summary={summary} />
      <div>
        <h4 className="text-[10px] font-medium uppercase tracking-wider text-[var(--arc-text-muted)]">{ACHIEVEMENTS_TITLE}</h4>
        <ul className="mt-1.5 grid grid-cols-[repeat(auto-fill,minmax(11rem,1fr))] gap-3">
          {summary.achievements.map((achievement) => (
            <li key={achievement.id}>
              <AchievementCard achievement={achievement} />
            </li>
          ))}
        </ul>
      </div>
    </>
  );
}
