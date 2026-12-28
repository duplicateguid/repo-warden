import { useReducer, useEffect, useRef, useCallback, useState, useMemo } from 'react';
import {
  defaultNotificationPreferences,
  type NotificationData,
  type NotificationPreferences,
} from '../lib/notification-types';
import {
  listNotifications,
  markNotificationsRead,
  markAllNotificationsRead as apiMarkAllRead,
  deleteNotifications as apiDeleteNotifications,
  emitNotificationMessage,
} from '../api/notifications';
import { getAuthToken } from '../lib/authToken';
import { readPreferencesOrdered } from '../lib/notification-preferences-io';
import { notificationDeepLink, requestDeepLink } from '../lib/deepLinkNavigation';
import {
  collapsesWithPreviousToast,
  notificationDisplay,
  shouldShowBrowserNotification,
  shouldShowToast,
  toastFnForSeverity,
  type ToastKey,
} from './useNotificationAlerts';
import {
  getBackoff,
  parseNotificationSocketMessage,
  visibleNotificationFromMessage,
} from './useNotificationSocket';
import { reducer, visibleNotifications } from './useNotificationStore';

// --- Public hook interface ---

export interface UseNotificationsReturn {
  notifications: NotificationData[];
  unreadCount: number;
  isConnected: boolean;
  isLoading: boolean;
  markRead: (ids: string[]) => Promise<void>;
  markAllRead: () => Promise<void>;
  deleteNotifications: (ids: string[]) => Promise<void>;
  refresh: () => Promise<void>;
  panelOpen: boolean;
  setPanelOpen: (open: boolean) => void;
  preferences: NotificationPreferences;
  updatePreferences: (prefs: NotificationPreferences) => void;
}

// --- Hook ---

export function useNotifications(): UseNotificationsReturn {
  const [state, dispatch] = useReducer(reducer, {
    notifications: [],
    unreadCount: 0,
    isLoading: true,
  });

  const [isConnected, setIsConnected] = useState(false);
  const [panelOpen, setPanelOpen] = useState(false);

  // `null` until the server answers. Preference-dependent handling is gated on
  // this so a failed fetch never installs a fabricated delivery policy.
  const [loadedPrefs, setLoadedPrefs] = useState<NotificationPreferences | null>(null);
  const prefsRef = useRef<NotificationPreferences | null>(null);

  const updatePreferences = useCallback((prefs: NotificationPreferences) => {
    setLoadedPrefs(prefs);
    prefsRef.current = prefs;
  }, []);

  const wsRef = useRef<WebSocket | null>(null);
  const reconnectAttempt = useRef(0);
  const reconnectTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const mountedRef = useRef(true);
  const panelOpenRef = useRef(panelOpen);
  const lastToastRef = useRef<ToastKey | null>(null);

  // Keep ref in sync so WS callback sees latest value without re-subscribing.
  useEffect(() => { panelOpenRef.current = panelOpen; }, [panelOpen]);

  // --- Initial data fetch ---
  const refresh = useCallback(async () => {
    dispatch({ type: 'SET_LOADING', value: true });
    try {
      const data = await listNotifications({ limit: 50 });
      if (mountedRef.current) {
        dispatch({
          type: 'SET_ALL',
          notifications: data.notifications ?? [],
          unreadCount: data.unreadCount ?? 0,
        });
      }
    } catch {
      if (mountedRef.current) dispatch({ type: 'SET_LOADING', value: false });
    }
  }, []);

  // Fetch preferences on mount, through the shared preferences ordering domain
  // so this read cannot resolve after an editor's save and reinstate the
  // snapshot the server took before that save was applied.
  useEffect(() => {
    let cancelled = false;
    readPreferencesOrdered()
      .then((prefs) => {
        // `null` means a save superseded this read, so its snapshot is stale.
        if (!cancelled && prefs) updatePreferences(prefs);
      })
      .catch(() => {
        // Leave preferences unloaded on failure: toasts and the panel fail open
        // until the real policy arrives, rather than applying the placeholder.
      });
    return () => { cancelled = true; };
  }, [updatePreferences]);

  useEffect(() => { refresh(); }, [refresh]);

  const handleIncomingNotification = useCallback((
    notif: NotificationData,
    decisions: { push?: boolean; inbox?: boolean } = {},
  ) => {
    // Digest summaries are shown but never archived — the events they roll up
    // are already in the store, so persisting the summary would double-count.
    //
    // Inbox and push are deliberately ASYMMETRIC, and the asymmetry is the
    // design rather than an oversight — do not "fix" it.
    //
    // Inbox is server-wins outright. It is not a second opinion: the server
    // knows the true preference state, including mutes made in another tab,
    // and a client re-deciding from a stale or never-loaded copy is what makes
    // the live feed disagree with the query path it is supposed to be a view
    // of. Suppressing on a local guess would silently empty the bell.
    //
    // Push, below, is the opposite: server AND local, conservative in both
    // directions, so whichever side is fresher can veto. That is what stops a
    // notification the user just muted from toasting while the save is still
    // in flight. "Don't interrupt me" tolerates a false negative; "don't show
    // me my own history" does not.
    if (!notif.transient && decisions.inbox !== false) {
      dispatch({ type: 'APPEND', notification: notif });
    }

    const prefs = prefsRef.current;
    const display = notificationDisplay(notif);

    // The server's push decision is honoured IN ADDITION to the local check,
    // never instead of it, so a stale local copy cannot let a suppressed
    // notification interrupt the user.
    if (
      decisions.push !== false
      && shouldShowToast(prefs, notif, panelOpenRef.current)
      && !collapsesWithPreviousToast(prefs, notif, lastToastRef.current)
    ) {
      lastToastRef.current = { type: notif.type, repoId: notif.repoId };
      // A notification that names a destination offers to take you there. It is
      // an explicit action rather than a click anywhere on the toast: a toast is
      // also how you learn something you did NOT ask about, and a whole-surface
      // hit target navigates people who were reaching for the close button.
      const link = notificationDeepLink(notif.actionUrl);
      toastFnForSeverity(notif.severity ?? 'info')(display.title, {
        description: display.body,
        duration: 5000,
        ...(link === undefined
          ? {}
          : { action: { label: 'Open', onClick: () => requestDeepLink(link) } }),
      });
    }

    if (decisions.push !== false && shouldShowBrowserNotification(
      prefs,
      notif,
      document.hidden,
      'Notification' in globalThis ? Notification.permission : undefined,
    )) {
      const popup = new Notification(display.title, { body: display.body, tag: notif.id });
      // The OS popup is shown only while the window is hidden, so clicking it is
      // unambiguous — it is the reader coming back to the app *for this*. Focus
      // first, or the navigation lands in a window still behind everything else.
      const link = notificationDeepLink(notif.actionUrl);
      if (link !== undefined) {
        popup.onclick = () => {
          globalThis.focus?.();
          requestDeepLink(link);
          popup.close();
        };
      }
    }
  }, []);

  // --- WebSocket connection ---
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
  }, [handleIncomingNotification]);

  useEffect(() => {
    connectWS();
    return () => {
      mountedRef.current = false;
      clearTimeout(reconnectTimer.current);
      wsRef.current?.close();
    };
  }, [connectWS]);

  // --- Actions ---

  const markRead = useCallback(async (ids: string[]) => {
    if (ids.length === 0) return;
    dispatch({ type: 'MARK_READ', ids: new Set(ids) });
    try {
      await markNotificationsRead(ids);
    } catch {
      // Optimistic update already applied; refresh to reconcile on failure
      refresh();
    }
  }, [refresh]);

  const markAllRead = useCallback(async () => {
    dispatch({ type: 'MARK_ALL_READ' });
    try {
      await apiMarkAllRead();
    } catch {
      refresh();
    }
  }, [refresh]);

  const deleteNotifs = useCallback(async (ids: string[]) => {
    if (ids.length === 0) return;
    dispatch({ type: 'DELETE', ids: new Set(ids) });
    try {
      await apiDeleteNotifications(ids);
    } catch {
      refresh();
    }
  }, [refresh]);

  // --- Preference-aware filtered view ---

  const filteredNotifications = useMemo(() => {
    return visibleNotifications(state.notifications, loadedPrefs);
  }, [state.notifications, loadedPrefs]);

  const filteredUnreadCount = useMemo(() => {
    return filteredNotifications.filter(n => !n.read).length;
  }, [filteredNotifications]);

  // Consumers still read a concrete object; the placeholder is safe to *render*
  // (the settings editor loads its own copy and refuses to save a fabricated
  // one), it is only unsafe to apply as a delivery policy.
  const preferences = useMemo(
    () => loadedPrefs ?? defaultNotificationPreferences(),
    [loadedPrefs],
  );

  return useMemo(() => ({
    notifications: filteredNotifications,
    unreadCount: filteredUnreadCount,
    isConnected,
    isLoading: state.isLoading,
    markRead,
    markAllRead,
    deleteNotifications: deleteNotifs,
    refresh,
    panelOpen,
    setPanelOpen,
    preferences,
    updatePreferences,
  }), [
    filteredNotifications,
    filteredUnreadCount,
    isConnected,
    state.isLoading,
    markRead,
    markAllRead,
    deleteNotifs,
    refresh,
    panelOpen,
    preferences,
    updatePreferences,
  ]);
}
