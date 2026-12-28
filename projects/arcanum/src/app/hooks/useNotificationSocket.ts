import { useEffect, useState } from 'react';
import { emitNotificationMessage } from '../api/notifications';
import { getAuthToken, refreshAuthToken } from '../lib/authToken';
import { reconnectDelay } from '../lib/backoff';
import { NOTIFICATIONS_RECONNECTED, type NotificationData } from '../lib/notification-types';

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

// --- Connection ---

/** What the server decided about one notification; absent means no opinion. */
export type DeliveryDecisions = Pick<NotificationSocketMessage, 'push' | 'inbox'>;

interface SocketHandlers {
  onNotification: (notif: NotificationData, decisions: DeliveryDecisions) => void;
  onConnectedChange: (connected: boolean) => void;
  /** Connected again after a failure: anything sent in between was missed. */
  onReconnected: () => void;
}

function socketURL(): string {
  const token = getAuthToken() ?? '';
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const tokenQuery = token ? `?token=${token}` : '';
  return `${proto}//${location.host}/ws/notifications${tokenQuery}`;
}

function handleSocketMessage(data: string, handlers: SocketHandlers): void {
  const msg = parseNotificationSocketMessage(data);
  if (!msg) return;

  emitNotificationMessage(msg);
  const notif = visibleNotificationFromMessage(msg);
  if (notif) handlers.onNotification(notif, { push: msg.push, inbox: msg.inbox });
}

/** Keeps a socket open until the returned function is called. */
function keepSocketOpen(handlers: SocketHandlers): () => void {
  // Browsers report a close after `close()` has returned, when a remounted hook
  // already has its next socket. So each run has its own flag.
  let stopped = false;
  let attempt = 0;
  let retryTimer: ReturnType<typeof setTimeout> | undefined;
  let socket: WebSocket;

  const connect = () => {
    let opened = false;
    const ws = new WebSocket(socketURL());
    socket = ws;

    ws.onopen = () => {
      if (stopped) return;
      opened = true;
      handlers.onConnectedChange(true);
      const recovered = attempt > 0;
      attempt = 0;
      if (recovered) handlers.onReconnected();
    };

    ws.onmessage = (event) => {
      if (!stopped) handleSocketMessage(event.data, handlers);
    };

    ws.onclose = () => {
      if (stopped) return;
      handlers.onConnectedChange(false);
      // A restarted daemon refuses the token of the previous one, and an idle
      // page makes no other request that would replace it.
      if (!opened) void refreshAuthToken();
      retryTimer = setTimeout(connect, reconnectDelay(attempt));
      attempt += 1;
    };

    ws.onerror = () => {
      // onclose will fire after onerror — reconnect handled there
      ws.close();
    };
  };

  connect();
  return () => {
    stopped = true;
    clearTimeout(retryTimer);
    socket.close();
  };
}

// --- Hook ---

/**
 * Holds the notifications WebSocket open, reconnecting with backoff, and passes
 * on every visible notification. Every message, silent ones included, is also
 * broadcast through `emitNotificationMessage`, and so is a reconnect, for which
 * `onReconnected` is called too. Returns whether it is connected.
 */
export function useNotificationSocket(
  onNotification: SocketHandlers['onNotification'],
  onReconnected: SocketHandlers['onReconnected'],
): boolean {
  const [isConnected, setIsConnected] = useState(false);

  useEffect(() => keepSocketOpen({
    onNotification,
    onConnectedChange: setIsConnected,
    onReconnected: () => {
      onReconnected();
      emitNotificationMessage({ type: NOTIFICATIONS_RECONNECTED, data: null });
    },
  }), [onNotification, onReconnected]);

  return isConnected;
}
