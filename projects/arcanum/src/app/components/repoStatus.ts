import { AlertCircle, AlertTriangle, CheckCircle, Download, GitPullRequest, Upload } from 'lucide-react';

/** How a repository's status looks on its card, by status. */
export const statusConfig: Record<string, { label: string; icon: typeof CheckCircle; color: string; bgColor: string; borderColor: string }> = {
  clean: {
    label: 'Clean',
    icon: CheckCircle,
    color: 'text-[var(--arc-accent-green)]',
    bgColor: 'bg-[var(--arc-accent-green)]/15',
    borderColor: 'border-[var(--arc-accent-green)]/50'
  },
  uncommitted: {
    label: 'Uncommitted',
    icon: AlertCircle,
    color: 'text-[var(--arc-accent-gold)]',
    bgColor: 'bg-[var(--arc-accent-gold)]/15',
    borderColor: 'border-[var(--arc-accent-gold)]/50'
  },
  ahead: {
    label: 'Ahead of Remote',
    icon: Upload,
    color: 'text-[var(--arc-accent-cyan)]',
    bgColor: 'bg-[var(--arc-accent-cyan)]/15',
    borderColor: 'border-[var(--arc-accent-cyan)]/50'
  },
  behind: {
    label: 'Behind Remote',
    icon: Download,
    color: 'text-[var(--arc-accent-blue)]',
    bgColor: 'bg-[var(--arc-accent-blue)]/15',
    borderColor: 'border-[var(--arc-accent-blue)]/50'
  },
  diverged: {
    label: 'Diverged',
    icon: GitPullRequest,
    color: 'text-[var(--arc-accent-purple)]',
    bgColor: 'bg-[var(--arc-accent-purple)]/15',
    borderColor: 'border-[var(--arc-accent-purple)]/50'
  },
  conflict: {
    label: 'Conflict',
    icon: AlertCircle,
    color: 'text-[var(--arc-accent-red)]',
    bgColor: 'bg-[var(--arc-accent-red)]/15',
    borderColor: 'border-[var(--arc-accent-red)]/50'
  },
  unreadable: {
    label: 'Cannot be read',
    icon: AlertTriangle,
    color: 'text-[var(--arc-accent-red)]',
    bgColor: 'bg-[var(--arc-accent-red)]/15',
    borderColor: 'border-[var(--arc-accent-red)]/50'
  }
};

export const defaultStatus = {
  label: 'Unknown',
  icon: AlertCircle,
  color: 'text-[var(--arc-text-secondary)]',
  bgColor: 'bg-[var(--arc-text-muted)]/15',
  borderColor: 'border-[var(--arc-text-muted)]/50'
};
