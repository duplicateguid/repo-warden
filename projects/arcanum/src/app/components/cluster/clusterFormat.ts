/** Pure helpers the cluster widgets and skin presenters share. */
import type { ChartMapping, WarningEvent } from './types';

const MINUTE_MS = 60_000;
const CRITICAL_REASONS = new Set(['CrashLoopBackOff', 'Error', 'OOMKilled']);

export function isCriticalReason(reason: string): boolean {
  return CRITICAL_REASONS.has(reason);
}

export function groupChartsByRepo(charts: readonly ChartMapping[]): Map<string, ChartMapping[]> {
  const groups = new Map<string, ChartMapping[]>();
  for (const chart of charts) {
    const existing = groups.get(chart.repoName) ?? [];
    existing.push(chart);
    groups.set(chart.repoName, existing);
  }
  return groups;
}

export function chartCount(count: number): string {
  return `${count} chart${count > 1 ? 's' : ''}`;
}

export function eventKey(e: WarningEvent): string {
  return `${e.namespace}-${e.type}-${e.reason}-${e.object}-${e.firstSeen}-${e.lastSeen}`;
}

/** How long ago a timestamp was, in the largest whole unit up to days. */
export function formatEventAge(timestamp: string): string {
  if (!timestamp) return '—';
  const mins = Math.floor((Date.now() - new Date(timestamp).getTime()) / MINUTE_MS);
  if (mins < 1) return '<1m';
  if (mins < 60) return `${mins}m`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs}h`;
  return `${Math.floor(hrs / 24)}d`;
}
