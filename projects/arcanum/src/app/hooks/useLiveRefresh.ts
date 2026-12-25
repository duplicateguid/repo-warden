import { useEffect, useRef } from 'react';
import { subscribeToNotificationMessages } from '../api/notifications';
import type { NotificationData } from '../lib/notification-types';

export interface LiveRefreshOptions {
  /** Debounce window in milliseconds for collapsing bursts of events. Default 500. */
  debounceMs?: number;
  /**
   * When true, events received while the tab is hidden are ignored and a single
   * refresh is fired once the tab becomes visible again. Default false.
   */
  visibilityGated?: boolean;
  /** When false, the subscription is inactive. Default true. */
  enabled?: boolean;
  /**
   * Optional predicate applied to each matching notification *before* debouncing.
   * Non-matching events are dropped so they cannot overwrite a relevant pending
   * event (e.g. filter by repoId). Defaults to accepting all.
   */
  filter?: (notification: NotificationData) => boolean;
}

function isNotificationMessage(
  message: { type: string; data: unknown },
): message is { type: 'notification'; data: NotificationData } {
  return (
    message.type === 'notification' &&
    typeof message.data === 'object' &&
    message.data !== null &&
    typeof (message.data as { type?: unknown }).type === 'string'
  );
}

/**
 * Subscribes to WebSocket notification messages and invokes `handler` whenever a
 * notification whose type is in `eventTypes` arrives. Bursts are debounced and the
 * handler receives the most recent matching notification payload.
 *
 * This is the shared foundation for event-driven UI refresh: data views subscribe
 * to the relevant backend event types and re-run their existing fetch functions
 * instead of waiting for a manual browser reload.
 */
export function useLiveRefresh(
  eventTypes: string[],
  handler: (notification: NotificationData) => void,
  options: LiveRefreshOptions = {},
): void {
  const { debounceMs = 500, visibilityGated = false, enabled = true, filter } = options;

  const handlerRef = useRef(handler);
  handlerRef.current = handler;

  const filterRef = useRef(filter);
  filterRef.current = filter;

  // Stable key so the effect only re-subscribes when the set of types changes.
  const typesKey = eventTypes.join(',');

  useEffect(() => {
    if (!enabled) return;

    const types = new Set(typesKey ? typesKey.split(',') : []);
    if (types.size === 0) return;

    let timer: ReturnType<typeof setTimeout> | undefined;
    let pending: NotificationData | null = null;

    const flush = () => {
      timer = undefined;
      const notif = pending;
      pending = null;
      if (notif) handlerRef.current(notif);
    };

    const scheduleFlush = () => {
      if (visibilityGated && typeof document !== 'undefined' && document.hidden) {
        // Defer until the tab is visible again; the latest pending event wins.
        return;
      }
      if (timer) clearTimeout(timer);
      timer = setTimeout(flush, debounceMs);
    };

    const handleVisibility = () => {
      if (typeof document !== 'undefined' && !document.hidden && pending) {
        scheduleFlush();
      }
    };

    const unsubscribe = subscribeToNotificationMessages((message) => {
      if (!isNotificationMessage(message)) return;
      if (!types.has(message.data.type)) return;
      if (filterRef.current && !filterRef.current(message.data)) return;
      pending = message.data;
      scheduleFlush();
    });

    if (visibilityGated && typeof document !== 'undefined') {
      document.addEventListener('visibilitychange', handleVisibility);
    }

    return () => {
      unsubscribe();
      if (visibilityGated && typeof document !== 'undefined') {
        document.removeEventListener('visibilitychange', handleVisibility);
      }
      if (timer) clearTimeout(timer);
    };
  }, [typesKey, debounceMs, visibilityGated, enabled]);
}
