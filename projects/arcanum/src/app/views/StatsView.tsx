import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { toast } from 'sonner';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { api, type UsageReport } from '../api/client';
import { useTopbar } from '../shell/ShellContext';
import { formatAgo, formatDay, formatDuration, share } from '../lib/usageTracking';

const RANGES = [7, 14, 30, 90] as const;
const DEFAULT_RANGE = 14;
const EXPORT_NAME = 'arcanum-stats.json';

const SECTION = 'flex min-w-0 flex-col gap-2 overflow-x-auto rounded-lg border border-[var(--arc-border)] bg-[var(--arc-bg-deep)] p-4';
const TABLE = 'w-full border-separate border-spacing-0 text-[13px]';
const TH = 'border-b border-[var(--arc-border)] px-2 py-1.5 text-left text-[11px] font-semibold uppercase tracking-wider text-[var(--arc-text-tertiary)]';
const TD = 'border-b border-[var(--arc-border)]/50 px-2 py-1.5 align-middle text-[var(--arc-text-secondary)] tabular-nums';
const NUM = 'text-right';
const EMPTY = 'text-xs text-[var(--arc-text-tertiary)]';
const BUTTON = 'rounded-md border border-[var(--arc-border)] px-2.5 py-1 text-xs font-normal leading-5 text-[var(--arc-text-secondary)] hover:text-[var(--arc-text-primary)] disabled:opacity-50';

function Section({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <section aria-label={title} className={SECTION}>
      <h2 className="text-sm font-semibold text-[var(--arc-text-primary)]">{title}</h2>
      {children}
    </section>
  );
}

function FeatureTable({ report }: Readonly<{ report: UsageReport }>) {
  const total = useMemo(() => report.features.reduce((sum, row) => sum + row.count, 0), [report.features]);
  if (report.features.length === 0) return <p className={EMPTY}>Nothing used yet.</p>;
  return (
    <table className={TABLE}>
      <thead>
        <tr>
          <th className={TH}>Feature</th>
          <th className={`${TH} ${NUM}`}>Uses</th>
          <th className={TH}>Share</th>
          <th className={`${TH} ${NUM}`}>Last used</th>
        </tr>
      </thead>
      <tbody>
        {report.features.map((row) => (
          <tr key={row.name}>
            <td className={`${TD} text-[var(--arc-text-primary)]`}>{row.name}</td>
            <td className={`${TD} ${NUM}`}>{row.count}</td>
            <td className={TD}>
              <span className="block h-1.5 w-28 overflow-hidden rounded-full bg-[var(--arc-bg-alt)]" title={`${share(row.count, total)}%`}>
                <span className="block h-full bg-[var(--arc-accent-cyan)]" style={{ width: `${share(row.count, total)}%` }} />
              </span>
            </td>
            <td className={`${TD} ${NUM}`}>{formatAgo(row.last)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function ErrorTable({ report }: Readonly<{ report: UsageReport }>) {
  if (report.errors.length === 0) return <p className={EMPTY}>No errors recorded.</p>;
  return (
    <table className={TABLE}>
      <thead>
        <tr>
          <th className={TH}>Last seen</th>
          <th className={TH}>Source</th>
          <th className={TH}>Message</th>
          <th className={`${TH} ${NUM}`}>Count</th>
        </tr>
      </thead>
      <tbody>
        {report.errors.map((row) => (
          <tr key={`${row.source}|${row.message}`}>
            <td className={`${TD} whitespace-nowrap`}>{formatAgo(row.last)}</td>
            <td className={`${TD} whitespace-nowrap`}>{row.source}</td>
            <td className={`${TD} break-words font-mono text-xs text-[var(--arc-text-primary)]`}>{row.message}</td>
            <td className={`${TD} ${NUM}`}>{row.count}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function CantripTable({ report }: Readonly<{ report: UsageReport }>) {
  if (report.cantrips.length === 0) return <p className={EMPTY}>No cantrips run yet.</p>;
  return (
    <table className={TABLE}>
      <thead>
        <tr>
          <th className={TH}>Cantrip</th>
          <th className={`${TH} ${NUM}`}>Runs</th>
          <th className={`${TH} ${NUM}`}>Failed</th>
          <th className={`${TH} ${NUM}`}>Median</th>
          <th className={`${TH} ${NUM}`}>Last run</th>
        </tr>
      </thead>
      <tbody>
        {report.cantrips.map((row) => (
          <tr key={row.name}>
            <td className={`${TD} text-[var(--arc-text-primary)]`}>{row.name}</td>
            <td className={`${TD} ${NUM}`}>{row.runs}</td>
            <td className={`${TD} ${NUM} ${row.failed > 0 ? 'text-[var(--arc-accent-red)]' : ''}`}>{row.failed}</td>
            <td className={`${TD} ${NUM}`}>{formatDuration(row.medianMs)}</td>
            <td className={`${TD} ${NUM}`}>{formatAgo(row.last)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function DayChart({ report }: Readonly<{ report: UsageReport }>) {
  const days = report.days;
  const most = Math.max(1, ...days.map((day) => day.count));
  if (days.length === 0) return null;
  return (
    <div>
      <ul className="flex h-24 items-end gap-1" aria-label="Actions per day">
        {days.map((day) => (
          <li
            key={day.date}
            title={`${formatDay(day.date)}: ${day.count}`}
            aria-label={`${formatDay(day.date)}: ${day.count}`}
            className="min-w-0 flex-1 rounded-t-sm bg-[var(--arc-accent-cyan)]/60"
            style={{ height: `${Math.max(2, Math.round((day.count / most) * 100))}%` }}
          />
        ))}
      </ul>
      <div className="mt-1 flex justify-between text-[11px] text-[var(--arc-text-tertiary)]">
        <span>{formatDay(days[0].date)}</span>
        <span>most in a day: {most === 1 && days.every((day) => day.count === 0) ? 0 : most}</span>
        <span>{formatDay(days[days.length - 1].date)}</span>
      </div>
    </div>
  );
}

function exportReport(report: UsageReport): void {
  const url = URL.createObjectURL(new Blob([JSON.stringify(report, null, 2)], { type: 'application/json' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = EXPORT_NAME;
  link.click();
  URL.revokeObjectURL(url);
}

/**
 * Which features get used, which errors occur and how cantrips fare, as
 * recorded on this machine.
 */
export function StatsView() {
  const [range, setRange] = useState<number>(DEFAULT_RANGE);
  const [report, setReport] = useState<UsageReport | null>(null);
  const [failed, setFailed] = useState(false);
  const [dialog, confirm] = useConfirmDialog();

  const subtitle = report ? `Recorded on this machine only · since ${formatDay(report.since)}` : undefined;
  useTopbar(useMemo(() => ({ subtitle, showSearch: false }), [subtitle]));

  const load = useCallback(async (days: number) => {
    try {
      setReport(await api.getUsageReport(days));
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }, []);

  useEffect(() => {
    void load(range);
  }, [load, range]);

  const reset = useCallback(async () => {
    const ok = await confirm({
      title: 'Reset stats',
      description: 'This forgets every recorded use, error and cantrip run. It cannot be undone.',
      confirmLabel: 'Reset',
      variant: 'destructive',
    });
    if (!ok) return;
    try {
      await api.resetUsage();
      toast.success('Stats reset');
      await load(range);
    } catch {
      toast.error('Could not reset the stats');
    }
  }, [confirm, load, range]);

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4 p-4">
      <div className="flex flex-wrap items-center gap-2">
        <div className="flex overflow-hidden rounded-md border border-[var(--arc-border)]" role="group" aria-label="Days shown in the chart">
          {RANGES.map((days) => (
            <button
              key={days}
              type="button"
              aria-pressed={range === days}
              onClick={() => setRange(days)}
              className={`px-2.5 py-1 text-xs font-normal leading-5 ${range === days ? 'bg-[var(--arc-bg-hover)] text-[var(--arc-text-primary)]' : 'text-[var(--arc-text-tertiary)] hover:text-[var(--arc-text-primary)]'}`}
            >
              {days}d
            </button>
          ))}
        </div>
        <span className="flex-1" />
        <button type="button" className={BUTTON} disabled={!report} onClick={() => report && exportReport(report)}>Export JSON</button>
        <button type="button" className={`${BUTTON} hover:text-[var(--arc-accent-red)]`} disabled={!report} onClick={() => void reset()}>Reset</button>
      </div>

      {failed && <p className={EMPTY}>Could not load the stats.</p>}
      {!failed && !report && <p className={EMPTY}>Loading…</p>}
      {report && (
        <>
          <Section title={`Actions per day, last ${range} days`}><DayChart report={report} /></Section>
          <div className="grid gap-4 lg:grid-cols-2">
            <Section title="Feature usage"><FeatureTable report={report} /></Section>
            <Section title="Cantrips"><CantripTable report={report} /></Section>
          </div>
          <Section title="Errors, grouped"><ErrorTable report={report} /></Section>
        </>
      )}
      {dialog}
    </div>
  );
}
