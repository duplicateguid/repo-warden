import { useEffect, useRef, useCallback, useState, useMemo } from 'react';
import {
  defaultNotificationPreferences,
  type NotificationData,
  type NotificationPreferences,
} from '../lib/notification-types';
import { readPreferencesOrdered } from '../lib/notification-preferences-io';
import { useNotificationAlerts } from './useNotificationAlerts';
import { useNotificationSocket, type DeliveryDecisions } from './useNotificationSocket';
import { useNotificationStore, visibleNotifications } from './useNotificationStore';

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
  const [panelOpen, setPanelOpen] = useState(false);

  // `null` until the server answers. Preference-dependent handling is gated on
  // this so a failed fetch never installs a fabricated delivery policy.
  const [loadedPrefs, setLoadedPrefs] = useState<NotificationPreferences | null>(null);
  const prefsRef = useRef<NotificationPreferences | null>(null);

  const updatePreferences = useCallback((prefs: NotificationPreferences) => {
    setLoadedPrefs(prefs);
    prefsRef.current = prefs;
  }, []);

  const mountedRef = useRef(true);
  const store = useNotificationStore(mountedRef);
  const raiseAlerts = useNotificationAlerts(prefsRef, panelOpen);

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

  const { append } = store;
  const handleIncomingNotification = useCallback((
    notif: NotificationData,
    decisions: DeliveryDecisions,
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
    if (!notif.transient && decisions.inbox !== false) append(notif);

    // The server's push decision is honoured IN ADDITION to the local check,
    // never instead of it, so a stale local copy cannot let a suppressed
    // notification interrupt the user.
    if (decisions.push !== false) raiseAlerts(notif);
  }, [append, raiseAlerts]);

  const isConnected = useNotificationSocket(mountedRef, handleIncomingNotification);

  // --- Preference-aware filtered view ---

  const filteredNotifications = useMemo(() => {
    return visibleNotifications(store.notifications, loadedPrefs);
  }, [store.notifications, loadedPrefs]);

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
    isLoading: store.isLoading,
    markRead: store.markRead,
    markAllRead: store.markAllRead,
    deleteNotifications: store.deleteNotifications,
    refresh: store.refresh,
    panelOpen,
    setPanelOpen,
    preferences,
    updatePreferences,
  }), [
    filteredNotifications,
    filteredUnreadCount,
    isConnected,
    store.isLoading,
    store.markRead,
    store.markAllRead,
    store.deleteNotifications,
    store.refresh,
    panelOpen,
    preferences,
    updatePreferences,
  ]);
}
