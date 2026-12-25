import type { SyntheticEvent } from 'react';
import { Shield } from 'lucide-react';
import type { ScanSummary, ScanStatus } from './types';

interface SecurityShieldBadgeProps {
  summary?: ScanSummary | null;
  status?: ScanStatus;
  onClick?: () => void;
}

export function SecurityShieldBadge({ summary, status, onClick }: Readonly<SecurityShieldBadgeProps>) {
  const handleActivate = (e: SyntheticEvent) => {
    e.stopPropagation();
    onClick?.();
  };

  if (status === 'building' || status === 'scanning') {
    return (
      <button
        type="button"
        className="flex items-center gap-1 text-[var(--arc-text-tertiary)] bg-[var(--arc-bg-alt)] px-1.5 py-0.5 rounded-sm border border-[var(--arc-border)] cursor-pointer hover:opacity-80 transition-opacity animate-pulse"
        onClick={handleActivate}
        title="Security scan in progress"
      >
        <Shield className="w-3 h-3" />
        <span className="text-[11px]">...</span>
      </button>
    );
  }

  if (status === 'failed') {
    return (
      <button
        type="button"
        className="flex items-center gap-1 text-[var(--arc-accent-red)] bg-[var(--arc-accent-red)]/10 px-1.5 py-0.5 rounded-sm border border-[var(--arc-accent-red)]/30 cursor-pointer hover:opacity-80 transition-opacity"
        onClick={handleActivate}
        title="Security scan failed"
      >
        <Shield className="w-3 h-3" />
        <span className="text-[11px]">!</span>
      </button>
    );
  }

  if (!summary) return null;

  let colorClass: string;
  let bgClass: string;
  let borderClass: string;
  let label: string;

  if (summary.critical > 0 || summary.high > 0) {
    colorClass = 'text-[var(--arc-accent-red)]';
    bgClass = 'bg-[var(--arc-accent-red)]/10';
    borderClass = 'border-[var(--arc-accent-red)]/30';
    const parts: string[] = [];
    if (summary.critical > 0) parts.push(`${summary.critical}C`);
    if (summary.high > 0) parts.push(`${summary.high}H`);
    label = parts.join(' ');
  } else if (summary.medium > 0) {
    colorClass = 'text-[var(--arc-accent-gold)]';
    bgClass = 'bg-[var(--arc-accent-gold)]/10';
    borderClass = 'border-[var(--arc-accent-gold)]/30';
    label = `${summary.medium}M`;
  } else {
    colorClass = 'text-[var(--arc-accent-green)]';
    bgClass = 'bg-[var(--arc-accent-green)]/10';
    borderClass = 'border-[var(--arc-accent-green)]/30';
    label = '✓';
  }

  return (
    <button
      type="button"
      className={`flex items-center gap-1 ${colorClass} ${bgClass} px-1.5 py-0.5 rounded-sm border ${borderClass} cursor-pointer hover:opacity-80 transition-opacity`}
      onClick={handleActivate}
      title="Security scan results"
    >
      <Shield className="w-3 h-3" />
      <span className="text-[11px]">{label}</span>
    </button>
  );
}
