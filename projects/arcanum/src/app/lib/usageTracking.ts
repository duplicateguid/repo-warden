import { useEffect } from 'react';
import * as client from '../api/client';
import { errorMessage } from './errorMessage';

const VIEW_NAMES: Record<string, string> = {
  '': 'Repositories view',
  'pull-requests': 'Pull Requests view',
  familiars: 'Familiars view',
  clusters: 'Clusters view',
  codex: 'Codex view',
  stats: 'Stats view',
  achievements: 'Achievements view',
  settings: 'Settings view',
  repo: 'Repository details',
};

const UI_SOURCE = 'UI';

/** The name a route is counted under, or undefined for a route nobody named. */
export function viewName(pathname: string): string | undefined {
  const first = pathname.split('/').find((segment) => segment !== '') ?? '';
  return VIEW_NAMES[first];
}

function send(event: client.UsageEvent): void {
  try {
    client.reportUsage(event);
  } catch {
    // Counting must never break the action being counted.
  }
}

/** Counts one use of a feature. */
export function trackFeature(name: string): void {
  send({ kind: 'feature', name });
}

/** Counts one error the dashboard ran into. */
export function trackError(source: string, message: string): void {
  if (message) send({ kind: 'error', source, message });
}

/** Counts a view each time the route changes to it. */
export function useTrackView(pathname: string): void {
  const name = viewName(pathname);
  useEffect(() => {
    if (name) trackFeature(name);
  }, [name]);
}

function reasonText(reason: unknown): string {
  return errorMessage(reason, typeof reason === 'string' ? reason : '');
}

/** Counts an error that an error boundary caught, as if it had been uncaught. */
export function trackRenderError(error: unknown): void {
  trackError(UI_SOURCE, reasonText(error));
}

/** Records uncaught errors and unhandled rejections. Returns the uninstaller. */
export function installErrorReporting(target: Window = window): () => void {
  const onError = (event: ErrorEvent) => trackError(UI_SOURCE, event.message);
  const onRejection = (event: PromiseRejectionEvent) => trackError(UI_SOURCE, reasonText(event.reason));
  target.addEventListener('error', onError);
  target.addEventListener('unhandledrejection', onRejection);
  return () => {
    target.removeEventListener('error', onError);
    target.removeEventListener('unhandledrejection', onRejection);
  };
}

const MS_PER_SECOND = 1000;
const MINUTE = 60;

/** A duration in milliseconds as "0.4s" or "1m 5s". */
export function formatDuration(ms: number): string {
  const seconds = ms / MS_PER_SECOND;
  if (seconds < MINUTE) return `${Math.round(seconds * 10) / 10}s`;
  return `${Math.floor(seconds / MINUTE)}m ${Math.round(seconds % MINUTE)}s`;
}

/** A count's share of a total as a whole percentage. */
export function share(count: number, total: number): number {
  return total > 0 ? Math.round((count / total) * 100) : 0;
}

/** "24 Dec" for a YYYY-MM-DD day or an ISO timestamp. */
export function formatDay(value: string): string {
  const date = new Date(value.length === 10 ? `${value}T00:00:00` : value);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' });
}
