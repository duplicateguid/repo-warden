export type Severity = 'Critical' | 'High' | 'Medium' | 'Low' | 'Negligible' | 'Unknown';

export type ScanStatus = 'idle' | 'building' | 'scanning' | 'complete' | 'failed';

export type FixStatus = 'idle' | 'creating_worktree' | 'analyzing' | 'fixing' | 'committing' | 'verifying' | 'creating_pr' | 'done' | 'failed';

export interface Vulnerability {
  package: string;
  installed: string;
  fixedIn: string;
  type: string;
  cve: string;
  severity: Severity;
  location?: string;
  description?: string;
  link?: string;
}

export interface ScanSummary {
  critical: number;
  high: number;
  medium: number;
  low: number;
  negligible: number;
  total: number;
}

export interface ScanResult {
  repoId: string;
  repoPath: string;
  branch: string;
  scannedAt: string;
  duration: string;
  vulnerabilities: Vulnerability[];
  summary: ScanSummary;
  rawOutput: string;
  error?: string;
  status: ScanStatus;
}

export interface FixProgress {
  step: number;
  status: 'pending' | 'running' | 'complete' | 'failed';
  message: string;
}

export interface FixResult {
  prURL?: string;
  fixedCount?: number;
  error?: string;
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
