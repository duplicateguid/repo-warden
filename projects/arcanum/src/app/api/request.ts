import { authHeaders, fetchWithAuth } from '../lib/authToken';
import type { UsageEvent } from './types/usage';

export const API_BASE = '/api';

export class ApiError extends Error {
  /**
   * `code` is the server's stable machine-readable reason, when it sent one.
   * It exists so a caller can branch on *which* refusal it got without matching
   * on the human message, which is meant to stay rewordable.
   */
  constructor(
    public status: number,
    message: string,
    public code?: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const res = await fetchWithAuth(`${API_BASE}${path}`, {
    headers: authHeaders(),
    ...options,
  });

  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: res.statusText }));
    const message = body.error || res.statusText;
    if (isServerFailure(res.status, path)) {
      reportUsage({ kind: 'error', source: 'API', message: `${options?.method ?? 'GET'} ${stripQuery(path)}: ${message}` });
    }
    throw new ApiError(res.status, message, body.code);
  }

  // A 204 has no body to parse; its callers expect nothing.
  if (res.status === NO_CONTENT_STATUS) return undefined as T;
  return res.json();
}

export const STATS_PATH = '/stats';
const STATS_EVENTS_PATH = `${STATS_PATH}/events`;
const SERVER_ERROR_STATUS = 500;
const NO_CONTENT_STATUS = 204;

function stripQuery(path: string): string {
  return path.split('?')[0];
}

/** A 5xx from anything but the stats endpoints, which must not report on themselves. */
function isServerFailure(status: number, path: string): boolean {
  return status >= SERVER_ERROR_STATUS && !path.startsWith(STATS_PATH);
}

/**
 * Records a usage event on this machine. It never throws and is never
 * awaited: losing a statistic must not affect the action that produced it.
 */
export function reportUsage(event: UsageEvent): void {
  try {
    fetchWithAuth(`${API_BASE}${STATS_EVENTS_PATH}`, {
      method: 'POST',
      headers: authHeaders(),
      body: JSON.stringify(event),
    }).catch(() => undefined);
  } catch {
    // Nothing to do: statistics are best-effort.
  }
}
