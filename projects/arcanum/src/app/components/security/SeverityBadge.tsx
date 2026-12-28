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
