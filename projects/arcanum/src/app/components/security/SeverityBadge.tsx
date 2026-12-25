import { severityConfig, type Severity } from './types';

interface SeverityBadgeProps {
  severity: Severity;
  compact?: boolean;
}

export function SeverityBadge({ severity, compact = false }: Readonly<SeverityBadgeProps>) {
  const config = severityConfig[severity];
  const label = compact ? severity[0] : config.label;

  return (
    <span
      className={`inline-flex items-center px-1.5 py-0.5 rounded-sm text-[10px] font-medium border ${config.color} ${config.bg} ${config.border}`}
    >
      {label}
    </span>
  );
}

interface SeverityDotProps {
  severity: Severity;
  className?: string;
}

const dotColors: Record<Severity, string> = {
  Critical: 'bg-[var(--arc-accent-red)]',
  High: 'bg-[var(--arc-accent-red)]/70',
  Medium: 'bg-[var(--arc-accent-gold)]',
  Low: 'bg-[var(--arc-accent-blue)]',
  Negligible: 'bg-[var(--arc-text-muted)]/50',
  Unknown: 'bg-[var(--arc-text-muted)]/50',
};

export function SeverityDot({ severity, className = '' }: Readonly<SeverityDotProps>) {
  return (
    <span className={`inline-block w-2 h-2 rounded-full ${dotColors[severity]} ${className}`} />
  );
}
