import { severityConfig, type Severity, type ScanSummary } from './types';

interface SummaryBarProps {
  summary: ScanSummary;
  onSeverityClick?: (severity: Severity) => void;
  activeSeverity?: Severity | null;
}

const severityKeys: { key: keyof ScanSummary; severity: Severity; abbr: string }[] = [
  { key: 'critical', severity: 'Critical', abbr: 'Crit' },
  { key: 'high', severity: 'High', abbr: 'High' },
  { key: 'medium', severity: 'Medium', abbr: 'Med' },
  { key: 'low', severity: 'Low', abbr: 'Low' },
  { key: 'negligible', severity: 'Negligible', abbr: 'Negl' },
];

export function SummaryBar({ summary, onSeverityClick, activeSeverity }: Readonly<SummaryBarProps>) {
  return (
    <div className="flex items-center gap-1.5 flex-wrap">
      {severityKeys.map(({ key, severity, abbr }) => {
        const config = severityConfig[severity];
        const count = summary[key];
        const isActive = activeSeverity === severity;
        const isZero = count === 0;
        const severityClass = `${config.color} ${config.bg} ${config.border}`;

        return (
          <button
            key={severity}
            onClick={() => onSeverityClick?.(severity)}
            className={`
              flex items-center gap-1 px-2.5 py-1.5 rounded-sm text-[11px] font-medium border cursor-pointer transition-all
              ${isZero
                ? 'text-[var(--arc-text-muted)]/40 bg-[var(--arc-bg-alt)] border-[var(--arc-border)]'
                : severityClass
              }
              ${isActive ? 'ring-1 ring-[var(--arc-accent-cyan)]' : ''}
              hover:opacity-80
            `}
          >
            <span>{count}</span>
            <span>{abbr}</span>
          </button>
        );
      })}

      <span className="text-[11px] text-[var(--arc-text-muted)] ml-1">
        Total: {summary.total}
      </span>
    </div>
  );
}
