import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { toast } from 'sonner';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { api, type UsageReport } from '../api/client';
import { useTopbar } from '../shell/ShellContext';
import { DataTable, type DataColumn } from '../skins/primitives/DataTable';
import { Surface } from '../skins/primitives/Surface';
import { SurfaceHeader } from '../skins/primitives/SurfaceHeader';
import { formatAgo, formatDay, formatDuration, share } from '../lib/usageTracking';

const RANGES = [7, 14, 30, 90] as const;
const DEFAULT_RANGE = 14;
const FEATURES_TITLE = 'Feature usage';
const CANTRIPS_TITLE = 'Cantrips';
const ERRORS_TITLE = 'Errors, grouped';
const EXPORT_NAME = 'arcanum-stats.json';

const SECTION = 'flex min-w-0 flex-col gap-2 overflow-x-auto rounded-lg';
const PRIMARY = 'text-[var(--arc-text-primary)]';
const NOWRAP = 'whitespace-nowrap';
const EMPTY = 'text-xs text-[var(--arc-text-tertiary)]';
const BUTTON = 'rounded-md border border-[var(--arc-border)] px-2.5 py-1 text-xs font-normal leading-5 text-[var(--arc-text-secondary)] hover:text-[var(--arc-text-primary)] disabled:opacity-50';

function Section({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <Surface aria-label={title} className={SECTION}>
      <SurfaceHeader title={title} />
      {children}
    </Surface>
  );
}

type FeatureRow = UsageReport['features'][number];
type CantripRow = UsageReport['cantrips'][number];
type ErrorRow = UsageReport['errors'][number];

const lastUsed = (row: Readonly<{ last: string }>) => formatAgo(row.last);
const primary = (text: string) => <span className={PRIMARY}>{text}</span>;

function ShareBar({ percent }: Readonly<{ percent: number }>) {
  return (
    <span className="block h-1.5 w-28 overflow-hidden rounded-full bg-[var(--arc-bg-alt)]" title={`${percent}%`}>
      <span className="block h-full bg-[var(--arc-accent-cyan)]" style={{ width: `${percent}%` }} />
    </span>
  );
}

function featureColumns(total: number): DataColumn<FeatureRow>[] {
  return [
    { id: 'feature', header: 'Feature', title: (row) => row.name, cell: (row) => primary(row.name) },
    { id: 'uses', header: 'Uses', numeric: true, cell: (row) => row.count },
    { id: 'share', header: 'Share', cell: (row) => <ShareBar percent={share(row.count, total)} /> },
    { id: 'last', header: 'Last used', numeric: true, cell: lastUsed },
  ];
}

const CANTRIP_COLUMNS: DataColumn<CantripRow>[] = [
  { id: 'cantrip', header: 'Cantrip', title: (row) => row.name, cell: (row) => primary(row.name) },
  { id: 'runs', header: 'Runs', numeric: true, cell: (row) => row.runs },
  {
    id: 'failed',
    header: 'Failed',
    numeric: true,
    cell: (row) => <span className={row.failed > 0 ? 'text-[var(--arc-accent-red)]' : undefined}>{row.failed}</span>,
  },
  { id: 'median', header: 'Median', numeric: true, cell: (row) => formatDuration(row.medianMs) },
  { id: 'last', header: 'Last run', numeric: true, cell: lastUsed },
];

const ERROR_COLUMNS: DataColumn<ErrorRow>[] = [
  { id: 'last', header: 'Last seen', cell: (row) => <span className={NOWRAP}>{formatAgo(row.last)}</span> },
  { id: 'source', header: 'Source', cell: (row) => <span className={NOWRAP}>{row.source}</span> },
  {
    id: 'message',
    header: 'Message',
    grow: true,
    title: (row) => row.message,
    cell: (row) => <span className={`break-words font-mono text-xs ${PRIMARY}`}>{row.message}</span>,
  },
  { id: 'count', header: 'Count', numeric: true, cell: (row) => row.count },
];

function FeatureTable({ report }: Readonly<{ report: UsageReport }>) {
  const columns = useMemo(() => featureColumns(report.features.reduce((sum, row) => sum + row.count, 0)), [report.features]);
  return <DataTable label={FEATURES_TITLE} columns={columns} rows={report.features} rowKey={(row) => row.name} empty="Nothing used yet." />;
}

function ErrorTable({ report }: Readonly<{ report: UsageReport }>) {
  return (
    <DataTable
      label={ERRORS_TITLE}
      columns={ERROR_COLUMNS}
      rows={report.errors}
      rowKey={(row) => `${row.source}|${row.message}`}
      empty="No errors recorded."
    />
  );
}

function CantripTable({ report }: Readonly<{ report: UsageReport }>) {
  return <DataTable label={CANTRIPS_TITLE} columns={CANTRIP_COLUMNS} rows={report.cantrips} rowKey={(row) => row.name} empty="No cantrips run yet." />;
}

function DayChart({ report }: Readonly<{ report: UsageReport }>) {
  const days = report.days;
  const most = Math.max(1, ...days.map((day) => day.count));
  if (days.length === 0) return null;
  // The `arc-chart-*` classes are hooks for a skin's stylesheet.
  return (
    <div className="arc-chart-window">
      <ul className="flex h-24 items-end gap-1" aria-label="Actions per day">
        {days.map((day) => (
          <li
            key={day.date}
            title={`${formatDay(day.date)}: ${day.count}`}
            aria-label={`${formatDay(day.date)}: ${day.count}`}
            className="arc-chart-bar min-w-0 flex-1 rounded-t-sm bg-[var(--arc-accent-cyan)]/60"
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
            <Section title={FEATURES_TITLE}><FeatureTable report={report} /></Section>
            <Section title={CANTRIPS_TITLE}><CantripTable report={report} /></Section>
          </div>
          <Section title={ERRORS_TITLE}><ErrorTable report={report} /></Section>
        </>
      )}
      {dialog}
    </div>
  );
}
