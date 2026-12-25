import { useEffect, useState } from 'react';
import { Star } from 'lucide-react';
import { api, type GolemAchievement, type GolemStatsResponse, type GolemStatsSummary } from '../api/client';
import { barHeight, describeWindow, formatSeconds, timesLabel } from '../lib/golemStats';

const WINDOWS = [
  { days: 7, label: '7d' },
  { days: 30, label: '30d' },
  { days: 0, label: 'All' },
] as const;
const DEFAULT_DAYS = 30;

const LABEL = 'text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium';
const TILE = 'rounded-sm bg-[var(--arc-bg-alt)] p-2';
const MUTED_NOTE = 'text-xs text-[var(--arc-text-tertiary)]';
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
  const failed = summary.latestFailed > 0 ? ` · ${summary.latestFailed} failed` : '';
  return (
    <div>
      <span className={LABEL}>gol {summary.typicalCommand}, latest {summary.latest.length}</span>
      <ul className="mt-1.5 flex h-14 items-end gap-1" aria-label={`Latest gol ${summary.typicalCommand} runs`}>
        {summary.latest.map((bar) => (
          <li
            key={bar.at}
            title={`${formatSeconds(bar.seconds)} · ${bar.passed ? 'passed' : 'failed'}`}
            aria-label={`${formatSeconds(bar.seconds)}, ${bar.passed ? 'passed' : 'failed'}`}
            style={{ height: `${barHeight(bar.seconds, summary.longestSeconds)}%` }}
            className={`w-3 rounded-t-sm ${bar.passed ? 'bg-[var(--arc-accent-green)]/70' : 'bg-[var(--arc-accent-red)]'}`}
          />
        ))}
      </ul>
      <span className={MUTED_NOTE}>longest {formatSeconds(summary.longestSeconds)}{failed}</span>
    </div>
  );
}

function StepLists({ summary }: Readonly<{ summary: GolemStatsSummary }>) {
  return (
    <>
      <div>
        <span className={LABEL}>Slowest</span>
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
        <span className={LABEL}>Fails most</span>
        {summary.failsMost.length === 0 ? (
          <p className={`mt-1 ${MUTED_NOTE}`}>Nothing failed</p>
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
        <span className="shrink-0 text-[var(--arc-accent-gold)]">earned</span>
      ) : (
        <>
          <span className="h-1 w-16 shrink-0 overflow-hidden rounded-full bg-[var(--arc-bg-alt)]" aria-hidden="true">
            <span className="block h-full bg-[var(--arc-accent-cyan)]" style={{ width: `${Math.round(achievement.progress * 100)}%` }} />
          </span>
          {achievement.detail && <span className="shrink-0 font-mono text-[var(--arc-text-secondary)]">{achievement.detail}</span>}
        </>
      )}
    </li>
  );
}

function StatsBody({ summary }: Readonly<{ summary: GolemStatsSummary }>) {
  if (summary.runs === 0) {
    return <p className={MUTED_NOTE}>No golem runs in the {describeWindow(summary.days)}.</p>;
  }
  return (
    <>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        <Tile value={String(summary.runs)} label="runs" />
        <Tile value={`${summary.passRate}%`} label="passed" />
        <Tile value={formatSeconds(summary.typicalSeconds)} label={`typical ${summary.typicalCommand}`} />
        <Tile value={formatSeconds(summary.totalSeconds)} label="spent running" />
      </div>
      <div className="grid gap-4 sm:grid-cols-3">
        <LatestRuns summary={summary} />
        <StepLists summary={summary} />
      </div>
    </>
  );
}

function PanelContent({ stats, failed }: Readonly<{ stats: GolemStatsResponse | null; failed: boolean }>) {
  if (failed) return <p className={MUTED_NOTE}>Could not read the golem stats.</p>;
  if (!stats) return <p className={MUTED_NOTE}>Loading…</p>;
  if (!stats.available) return <p className={MUTED_NOTE}>Golem has not saved any runs for this repository on this machine.</p>;
  return (
    <>
      <StatsBody summary={stats.summary} />
      <div>
        <span className={LABEL}>Achievements</span>
        <ul className="mt-1.5 space-y-1.5">
          {stats.summary.achievements.map((achievement) => (
            <AchievementRow key={achievement.id} achievement={achievement} />
          ))}
        </ul>
      </div>
    </>
  );
}

/**
 * The golem runs saved on this machine for one repository: how many, how
 * often they pass, how long they take, and what is slowest or fails most.
 */
export function GolemStatsPanel({ repoId }: Readonly<{ repoId: string }>) {
  const [days, setDays] = useState<number>(DEFAULT_DAYS);
  const [stats, setStats] = useState<GolemStatsResponse | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let current = true;
    api.getGolemStats(repoId, days)
      .then((res) => {
        if (!current) return;
        setStats(res);
        setFailed(false);
      })
      .catch(() => {
        if (current) setFailed(true);
      });
    return () => { current = false; };
  }, [repoId, days]);

  return (
    <section aria-label="Golem stats" className="space-y-3 border-t border-[var(--arc-border)] pt-4">
      <div className="flex items-center gap-2">
        <h3 className="text-sm font-semibold text-[var(--arc-text-primary)]">Golem stats</h3>
        <span className={MUTED_NOTE}>{describeWindow(days)} · runs saved on this machine</span>
        <span className="flex-1" />
        <div className="flex overflow-hidden rounded-sm border border-[var(--arc-border)]">
          {WINDOWS.map((option) => (
            <button
              key={option.days}
              type="button"
              aria-pressed={days === option.days}
              onClick={() => setDays(option.days)}
              className={`px-2 py-0.5 text-[11px] font-normal leading-5 ${days === option.days ? 'bg-[var(--arc-bg-hover)] text-[var(--arc-text-primary)]' : 'text-[var(--arc-text-tertiary)] hover:text-[var(--arc-text-primary)]'}`}
            >
              {option.label}
            </button>
          ))}
        </div>
      </div>
      <PanelContent stats={stats} failed={failed} />
    </section>
  );
}
