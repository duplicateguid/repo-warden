import { toast } from 'sonner';
import {
  isDigestType,
  shouldDeliver,
  shouldDesktopNotify,
  shouldDigest,
  NOTIFICATION_SESSION_WAITING,
  type NotificationData,
  type NotificationPreferences,
} from '../lib/notification-types';

type ToastAction = { label: string; onClick: () => void };
type ToastFn = (
  message: string,
  data?: { description?: string; duration?: number; action?: ToastAction },
) => void;

export interface NotificationDisplay {
  title: string;
  /** Mirrors `NotificationData.detail`, which is optional; both consumers
   *  (sonner's `description`, `Notification.body`) accept undefined. */
  body?: string;
}

/** The identity of the most recently shown toast, used to fold burst repeats. */
export interface ToastKey {
  type: string;
  repoId?: string;
}

/** Map a notification severity to its sonner toast function. */
export function toastFnForSeverity(severity: NotificationData['severity']): ToastFn {
  switch (severity) {
    case 'error':
      return toast.error;
    case 'warning':
      return toast.warning;
    case 'success':
      return toast.success;
    case 'info':
      return toast.info;
    default:
      return toast.info;
  }
}

export function notificationPassesPreferences(
  notif: NotificationData,
  prefs: NotificationPreferences,
): boolean {
  return shouldDeliver(prefs, notif);
}

export function notificationDisplay(notif: NotificationData): NotificationDisplay {
  return { title: notif.title, body: notif.detail };
}

/**
 * `null` means the server's preferences have not arrived yet.
 *
 * Every predicate below accepts it and takes a deliberate branch rather than
 * substituting the placeholder object: its digest defaults do not represent
 * the server policy. Toasts and the panel fail open in that window; desktop
 * popups stay closed, matching the per-category opt-in default.
 */
export type EffectivePreferences = NotificationPreferences | null;

/**
 * Decide whether a notification raises a toast. It must be deliverable and the
 * panel must be closed, and — the crux of the digest fix — a notification that
 * will be rolled into a server-side digest is suppressed here so it is not both
 * digested and toasted. Digest summaries themselves are deliverable and toast
 * normally.
 */
export function shouldShowToast(
  prefs: EffectivePreferences,
  notif: NotificationData,
  panelOpen: boolean,
): boolean {
  if (panelOpen) return false;
  if (!prefs) return true;
  if (shouldDigest(prefs, notif)) return false;
  return shouldDeliver(prefs, notif);
}

/**
 * Fold a burst of the same event on the same repo into one toast. Only applies
 * when digest mode is off — digest subsumes collapsing — and only for events
 * that carry a repo. Returns true when this notification repeats the previous
 * toast and should therefore be dropped. A waiting session is never folded:
 * each one is a separate prompt that needs an answer.
 */
export function collapsesWithPreviousToast(
  prefs: EffectivePreferences,
  notif: NotificationData,
  last: ToastKey | null,
): boolean {
  if (!prefs) return false;
  if (!prefs.collapseRepeats || prefs.digest.enabled) return false;
  if (notif.type === NOTIFICATION_SESSION_WAITING) return false;
  if (!last || !notif.repoId) return false;
  return last.type === notif.type && last.repoId === notif.repoId;
}

/**
 * Decide whether a notification raises a desktop popup. Desktop is now a
 * per-category opt-in (fixes B7); `desktopWhenHidden` still gates it to the
 * background, and digest interaction mirrors the toast path: a digested event's
 * desktop popup is suppressed when the digest includes desktop, and a digest
 * summary only pops when the digest includes desktop.
 */
export function shouldShowBrowserNotification(
  prefs: EffectivePreferences,
  notif: NotificationData,
  documentHidden: boolean,
  notificationPermission?: NotificationPermission,
): boolean {
  if (notificationPermission !== 'granted') return false;
  if (!prefs) return false;
  if (!shouldDesktopNotify(prefs, notif)) return false;
  if (prefs.desktopWhenHidden && !documentHidden) return false;
  if (isDigestType(notif.type)) return prefs.digest.includeDesktop;
  if (shouldDigest(prefs, notif) && prefs.digest.includeDesktop) return false;
  return true;
}
