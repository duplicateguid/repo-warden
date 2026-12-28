import { shouldDeliver, type NotificationData } from '../lib/notification-types';
import type { EffectivePreferences } from './useNotificationAlerts';

/**
 * Non-transient notifications the panel may list. Before preferences load every
 * archived notification is shown rather than applying a fabricated policy.
 */
export function visibleNotifications(
  notifications: readonly NotificationData[],
  prefs: EffectivePreferences,
): NotificationData[] {
  return notifications.filter(n =>
    !n.transient
    && (!prefs || shouldDeliver(prefs, n)));
}

// --- State + reducer ---

export interface NotificationState {
  notifications: NotificationData[];
  unreadCount: number;
  isLoading: boolean;
}

type Action =
  | { type: 'SET_ALL'; notifications: NotificationData[]; unreadCount: number }
  | { type: 'APPEND'; notification: NotificationData }
  | { type: 'MARK_READ'; ids: Set<string> }
  | { type: 'MARK_ALL_READ' }
  | { type: 'DELETE'; ids: Set<string> }
  | { type: 'SET_LOADING'; value: boolean };

export function reducer(state: NotificationState, action: Action): NotificationState {
  switch (action.type) {
    case 'SET_ALL':
      return {
        ...state,
        notifications: action.notifications,
        unreadCount: action.unreadCount,
        isLoading: false,
      };
    case 'APPEND': {
      const exists = state.notifications.some(n => n.id === action.notification.id);
      if (exists) return state;
      return {
        ...state,
        notifications: [action.notification, ...state.notifications],
        unreadCount: action.notification.read ? state.unreadCount : state.unreadCount + 1,
      };
    }
    case 'MARK_READ': {
      let delta = 0;
      const updated = state.notifications.map(n => {
        if (action.ids.has(n.id) && !n.read) {
          delta++;
          return { ...n, read: true };
        }
        return n;
      });
      return { ...state, notifications: updated, unreadCount: Math.max(0, state.unreadCount - delta) };
    }
    case 'MARK_ALL_READ':
      return {
        ...state,
        notifications: state.notifications.map(n => ({ ...n, read: true })),
        unreadCount: 0,
      };
    case 'DELETE': {
      let delta = 0;
      const filtered = state.notifications.filter(n => {
        if (action.ids.has(n.id)) {
          if (!n.read) delta++;
          return false;
        }
        return true;
      });
      return { ...state, notifications: filtered, unreadCount: Math.max(0, state.unreadCount - delta) };
    }
    case 'SET_LOADING':
      return { ...state, isLoading: action.value };
  }
}
