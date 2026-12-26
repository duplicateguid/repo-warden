import { useEffect, useState } from 'react';
import { api, type GolemStatsDetail, type GolemStatsResponse, type GolemStatsSummary } from '../api/client';
import { describeWindow } from '../lib/golemStats';
import { MUTED_NOTE } from '../skins/golemParts';
import { SkinSlot } from '../skins/SkinSlot';

const WINDOWS = [
  { days: 7, label: '7d' },
  { days: 30, label: '30d' },
  { days: 0, label: 'All' },
] as const;
const DEFAULT_DAYS = 30;

/** What the golem stats slot takes. */
export interface StatsBoardProps {
  summary: GolemStatsSummary;
  /** Absent when arc summarised the runs itself, without `gol stats --json`. */
  golem?: GolemStatsDetail;
}

const LOADING = <p className={MUTED_NOTE}>Loading…</p>;

function PanelContent({ stats, failed }: Readonly<{ stats: GolemStatsResponse | null; failed: boolean }>) {
  if (failed) return <p className={MUTED_NOTE}>Could not read the golem stats.</p>;
  if (!stats) return LOADING;
  if (!stats.available) return <p className={MUTED_NOTE}>Golem has not saved any runs or security scans for this repository on this machine.</p>;
  return <SkinSlot name="golemStats" fallback={LOADING} summary={stats.summary} golem={stats.golem} />;
}

/**
 * The golem stats saved on this machine for one repository: how many runs, how
 * often they pass, how long they take, what is slowest or fails most, what the
 * security scans found, and the achievements.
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
        <span className={MUTED_NOTE}>{describeWindow(days)} · saved on this machine</span>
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
