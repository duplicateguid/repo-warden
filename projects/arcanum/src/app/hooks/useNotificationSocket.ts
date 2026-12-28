import { useCallback, useEffect, useRef, useState, type RefObject } from 'react';
import { emitNotificationMessage } from '../api/notifications';
import { getAuthToken } from '../lib/authToken';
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

function getBackoff(attempt: number): number {
  return Math.min(BACKOFF_BASE * Math.pow(2, attempt), BACKOFF_MAX);
}

// --- Hook ---

/** What the server decided about one notification; absent means no opinion. */
export type DeliveryDecisions = Pick<NotificationSocketMessage, 'push' | 'inbox'>;

/**
 * Holds the notifications WebSocket open, reconnecting with backoff, and passes
 * on every visible notification. Every message, silent ones included, is also
 * broadcast through `emitNotificationMessage`. Returns whether it is connected.
 */
export function useNotificationSocket(
  mountedRef: RefObject<boolean>,
  handleIncomingNotification: (notif: NotificationData, decisions: DeliveryDecisions) => void,
): boolean {
  const [isConnected, setIsConnected] = useState(false);
  const wsRef = useRef<WebSocket | null>(null);
  const reconnectAttempt = useRef(0);
  const reconnectTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const connectWS = useCallback(() => {
    const token = getAuthToken() ?? '';
    const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
    const tokenQuery = token ? `?token=${token}` : '';
    const url = `${proto}//${location.host}/ws/notifications${tokenQuery}`;

    const ws = new WebSocket(url);
    wsRef.current = ws;

    ws.onopen = () => {
      if (!mountedRef.current) return;
      setIsConnected(true);
      reconnectAttempt.current = 0;
    };

    ws.onmessage = (event) => {
      if (!mountedRef.current) return;
      const msg = parseNotificationSocketMessage(event.data);
      if (!msg) return;

      emitNotificationMessage(msg);
      const notif = visibleNotificationFromMessage(msg);
      if (!notif) return;

      handleIncomingNotification(notif, { push: msg.push, inbox: msg.inbox });
    };

    ws.onclose = () => {
      if (!mountedRef.current) return;
      setIsConnected(false);
      wsRef.current = null;
      const delay = getBackoff(reconnectAttempt.current);
      reconnectAttempt.current++;
      reconnectTimer.current = setTimeout(() => {
        if (mountedRef.current) connectWS();
      }, delay);
    };

    ws.onerror = () => {
      // onclose will fire after onerror — reconnect handled there
      ws.close();
    };
  }, [mountedRef, handleIncomingNotification]);

  useEffect(() => {
    connectWS();
    return () => {
      mountedRef.current = false;
      clearTimeout(reconnectTimer.current);
      wsRef.current?.close();
    };
  }, [mountedRef, connectWS]);

  return isConnected;
}
