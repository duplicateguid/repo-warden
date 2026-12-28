import type { NotificationData } from '../lib/notification-types';

export interface NotificationSocketMessage {
  type: string;
  data: unknown;
  /**
   * The server's decision on whether this may reach the live surfaces at all.
   * Absent means the server expressed no opinion and the local check stands
   * alone.
   */
  push?: boolean;
  /**
   * The server's decision on whether this belongs in the bell/inbox. It is a
   * separate field from `push` because the two are SUPPOSED to disagree: a
   * silent transport signal is `push: true, inbox: false` — it reaches the
   * client so a pane can live-refresh, and is never history.
   *
   * Honoured rather than recomputed because only the server knows the true
   * preference state; a client reasoning from a stale or never-loaded copy
   * disagrees with the query path it is supposed to be a live view of.
   */
  inbox?: boolean;
}

export function parseNotificationSocketMessage(data: string): NotificationSocketMessage | null {
  try {
    return JSON.parse(data) as NotificationSocketMessage;
  } catch {
    return null;
  }
}

export function visibleNotificationFromMessage(msg: NotificationSocketMessage): NotificationData | null {
  if (msg.type !== 'notification') {
    return null;
  }

  const data = msg.data;
  if (!data || typeof data !== 'object') {
    return null;
  }

  const notif = data as NotificationData;
  return notif.silent ? null : notif;
}

// --- WebSocket backoff ---

const BACKOFF_BASE = 1000;
const BACKOFF_MAX = 30_000;

export function getBackoff(attempt: number): number {
  return Math.min(BACKOFF_BASE * Math.pow(2, attempt), BACKOFF_MAX);
}
