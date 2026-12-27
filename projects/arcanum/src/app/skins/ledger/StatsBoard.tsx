import type { GolemStatsSummary } from '../../api/client';
import type { StatsBoardProps } from '../../components/GolemStatsPanel';
import { formatSeconds, timesLabel } from '../../lib/golemStats';
import { golemSections, type StatList, type StatSection } from '../golemSections';
import {
  AchievementsLine,
  FAILS_TITLE,
  latestCaption,
  longestCaption,
  moreText,
  MUTED_NOTE,
  noRunsText,
  NOTHING_FAILED,
  RecentAchievements,
  RunBars,
  SLOWEST_TITLE,
  Sparkline,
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

function ListRows({ list }: Readonly<{ list: StatList }>) {
  return (
    <div className="min-w-0">
      <span className={LABEL}>{list.title}</span>
      {list.rows.length === 0 ? (
        <p className={`mt-1 ${MUTED_NOTE}`}>{list.empty}</p>
      ) : (
        <ul className="mt-1 space-y-0.5" aria-label={list.title}>
          {list.rows.map((row) => (
            <li key={row.key} className={ROW}>
              <span className="truncate">{row.name}</span>
              <span className={VALUE}>{row.value}</span>
            </li>
          ))}
        </ul>
      )}
      {list.more > 0 && <p className={MUTED_NOTE}>{moreText(list.more)}</p>}
    </div>
  );
}

function Section({ section }: Readonly<{ section: StatSection }>) {
  return (
    <section aria-label={section.title} className="space-y-2">
      <h4 className={LABEL}>{section.title}</h4>
      {section.note && <p className={MUTED_NOTE}>{section.note}</p>}
      <dl className="space-y-0.5">
        {section.facts.map((fact) => (
          <div key={fact.label} className="grid grid-cols-[8rem_minmax(0,1fr)] gap-3 text-xs">
            <dt className="text-[var(--arc-text-tertiary)]">{fact.label}</dt>
            <dd className="text-[var(--arc-text-secondary)]">
              {fact.spark && <Sparkline spark={fact.spark} />} <span>{fact.value}</span>
            </dd>
          </div>
        ))}
      </dl>
      {section.lists.length > 0 && (
        <div className="grid gap-4 sm:grid-cols-3">
          {section.lists.map((list) => (
            <ListRows key={list.title} list={list} />
          ))}
        </div>
      )}
    </section>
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

/** The Ledger golem stats: tiles, lists, the sections golem adds and how many achievements are earned. */
export function StatsBoard({ summary, golem, achievementsHref }: Readonly<StatsBoardProps>) {
  return (
    <>
      <Summary summary={summary} />
      {golemSections(golem, summary.days).map((section) => (
        <Section key={section.title} section={section} />
      ))}
      <AchievementsLine achievements={summary.achievements} href={achievementsHref} className={LABEL} />
      <RecentAchievements achievements={summary.achievements} shown={achievementsHref !== undefined} className={LABEL} />
    </>
  );
}
