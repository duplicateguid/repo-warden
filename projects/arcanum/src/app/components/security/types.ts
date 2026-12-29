import type { Severity } from '../../api/generated/security';

export type * from '../../api/generated/security';

export interface FixProgress {
  step: number;
  status: 'pending' | 'running' | 'complete' | 'failed';
  message: string;
}

export const severityConfig: Record<Severity, { color: string; bg: string; border: string; label: string; rank: number }> = {
  Critical: {
    color: 'text-[var(--arc-accent-red)]',
    bg: 'bg-[var(--arc-accent-red)]/15',
    border: 'border-[var(--arc-accent-red)]/30',
    label: 'Critical',
    rank: 0,
  },
  High: {
    color: 'text-[var(--arc-accent-red)]/80',
    bg: 'bg-[var(--arc-accent-red)]/10',
    border: 'border-[var(--arc-accent-red)]/20',
    label: 'High',
    rank: 1,
  },
  Medium: {
    color: 'text-[var(--arc-accent-gold)]',
    bg: 'bg-[var(--arc-accent-gold)]/15',
    border: 'border-[var(--arc-accent-gold)]/30',
    label: 'Medium',
    rank: 2,
  },
  Low: {
    color: 'text-[var(--arc-accent-blue)]',
    bg: 'bg-[var(--arc-accent-blue)]/15',
    border: 'border-[var(--arc-accent-blue)]/30',
    label: 'Low',
    rank: 3,
  },
  Negligible: {
    color: 'text-[var(--arc-text-muted)]',
    bg: 'bg-[var(--arc-bg-alt)]',
    border: 'border-[var(--arc-border)]',
    label: 'Negligible',
    rank: 4,
  },
  Unknown: {
    color: 'text-[var(--arc-text-muted)]',
    bg: 'bg-[var(--arc-bg-alt)]',
    border: 'border-[var(--arc-border)]',
    label: 'Unknown',
    rank: 5,
  },
};
