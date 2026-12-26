/**
 * The Tarot golem stats: the summary as a card with the run chart in its arch,
 * the slow and failing steps as paper tables, the security and reliability
 * sections as paper panels, and each achievement as a card.
 * It takes the same props as the Ledger board and fetches nothing.
 */
import type { GolemAchievement, GolemStatsSummary } from '../../api/client';
import type { StatsBoardProps } from '../../components/GolemStatsPanel';
import { describeWindow, formatSeconds, timesLabel } from '../../lib/golemStats';
import { golemSections, type ListRow, type StatList, type StatSection } from '../golemSections';
import {
  AchievementMark,
  ACHIEVEMENTS_TITLE,
  achievementGroups,
  achievementState,
  FAILS_TITLE,
  latestCaption,
  longestCaption,
  moreText,
  MUTED_NOTE,
  noRunsText,
  NOTHING_FAILED,
  ProgressBar,
  RunBars,
  SLOWEST_TITLE,
  Sparkline,
  totals,
} from '../golemParts';
import { CARD_FONT } from '../primitives/cardParts';
import { DataTable, type DataColumn } from '../primitives/DataTable';
import { EntityCard } from '../primitives/EntityCard';
import { Surface } from '../primitives/Surface';
import { SurfaceHeader } from '../primitives/SurfaceHeader';

const SUMMARY_NAME = 'Golem runs';
const SMALL_TEXT = 'text-[11px] text-[var(--arc-text-muted)]';
const GROUP_HEADING = 'text-[10px] font-medium uppercase tracking-wider text-[var(--arc-text-muted)]';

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

const LIST_COLUMNS: DataColumn<ListRow>[] = [
  { id: 'name', header: 'Name', grow: true, cell: (row) => row.name },
  { id: 'value', header: 'Value', numeric: true, cell: (row) => row.value },
];

function ListTable({ list }: Readonly<{ list: StatList }>) {
  return (
    <Surface aria-label={list.title}>
      <SurfaceHeader level={3} title={list.title} />
      <DataTable label={list.title} columns={LIST_COLUMNS} rows={list.rows} rowKey={(row) => row.key} empty={list.empty} />
      {list.more > 0 && <p className={SMALL_TEXT}>{moreText(list.more)}</p>}
    </Surface>
  );
}

function SectionPanel({ section }: Readonly<{ section: StatSection }>) {
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <Surface aria-label={section.title}>
        <SurfaceHeader level={3} title={section.title} />
        {section.note && <p className={MUTED_NOTE}>{section.note}</p>}
        <dl className="grid gap-x-4 gap-y-2 sm:grid-cols-2">
          {section.facts.map((fact) => (
            <div key={fact.label} className="flex min-w-0 flex-col">
              <dt className={SMALL_TEXT}>{fact.label}</dt>
              <dd className="text-xs text-[var(--arc-text-primary)]">
                {fact.spark && <Sparkline spark={fact.spark} />} <span>{fact.value}</span>
              </dd>
            </div>
          ))}
        </dl>
      </Surface>
      {section.lists.length > 0 && (
        <div className="grid items-start gap-3 sm:grid-cols-[repeat(auto-fill,minmax(18rem,1fr))]">
          {section.lists.map((list) => (
            <ListTable key={list.title} list={list} />
          ))}
        </div>
      )}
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
  const { status, hasProgress, detail } = achievementState(achievement);
  return (
    <div className="flex w-full flex-col items-center gap-1">
      {status && <p className="text-xs font-semibold text-[var(--arc-accent-gold)]">{status}</p>}
      {hasProgress && <ProgressBar progress={achievement.progress} className="block w-3/4 border border-[var(--arc-border)]" />}
      {detail && <span className="font-mono text-xs text-[var(--arc-text-secondary)]">{detail}</span>}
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
      art={<AchievementMark achievement={achievement} className="h-16 w-16" starClassName={tone} />}
    >
      <p className="text-xs text-[var(--arc-text-muted)]">{achievement.description}</p>
      <div className="mt-auto flex w-full flex-col items-center">
        <AchievementProgress achievement={achievement} />
      </div>
    </EntityCard>
  );
}

function Achievements({ achievements }: Readonly<{ achievements: GolemAchievement[] }>) {
  return (
    <div>
      <h4 className={GROUP_HEADING}>{ACHIEVEMENTS_TITLE}</h4>
      {achievementGroups(achievements).map((group) => (
        <div key={group.id} className="mt-1.5">
          {group.title && <h5 className={GROUP_HEADING}>{group.title}</h5>}
          <ul className="mt-1.5 grid grid-cols-[repeat(auto-fill,minmax(11rem,1fr))] gap-3" aria-label={group.title}>
            {group.achievements.map((achievement) => (
              <li key={achievement.id}>
                <AchievementCard achievement={achievement} />
              </li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
}

export function StatsBoard({ summary, golem }: Readonly<StatsBoardProps>) {
  return (
    <>
      <Summary summary={summary} />
      {golemSections(golem, summary.days).map((section) => (
        <SectionPanel key={section.title} section={section} />
      ))}
      <Achievements achievements={summary.achievements} />
    </>
  );
}
