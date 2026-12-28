import { useCallback, useEffect, useRef, type RefObject } from 'react';
import { toast } from 'sonner';
import { notificationDeepLink, requestDeepLink } from '../lib/deepLinkNavigation';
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

/** Show a notification as a toast. */
function showToast(notif: NotificationData): void {
  const display = notificationDisplay(notif);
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

/** Show a notification as an operating system popup. */
function showBrowserNotification(notif: NotificationData): void {
  const display = notificationDisplay(notif);
  const popup = new Notification(display.title, { body: display.body, tag: notif.id });
  // The OS popup is shown only while the window is hidden, so clicking it is
  // unambiguous — it is the reader coming back to the app *for this*. Focus
  // first, or the navigation lands in a window still behind everything else.
  const link = notificationDeepLink(notif.actionUrl);
  if (link === undefined) return;
  popup.onclick = () => {
    globalThis.focus?.();
    requestDeepLink(link);
    popup.close();
  };
}

/**
 * Returns a stable function that interrupts the user with a notification, as a
 * toast, a desktop popup, both or neither, as the preferences say.
 */
export function useNotificationAlerts(
  prefsRef: RefObject<EffectivePreferences>,
  panelOpen: boolean,
): (notif: NotificationData) => void {
  const panelOpenRef = useRef(panelOpen);
  const lastToastRef = useRef<ToastKey | null>(null);

  // Keep ref in sync so the returned function never has to change.
  useEffect(() => { panelOpenRef.current = panelOpen; }, [panelOpen]);

  return useCallback((notif: NotificationData) => {
    const prefs = prefsRef.current;
    if (
      shouldShowToast(prefs, notif, panelOpenRef.current)
      && !collapsesWithPreviousToast(prefs, notif, lastToastRef.current)
    ) {
      lastToastRef.current = { type: notif.type, repoId: notif.repoId };
      showToast(notif);
    }

    const permission = 'Notification' in globalThis ? Notification.permission : undefined;
    if (shouldShowBrowserNotification(prefs, notif, document.hidden, permission)) {
      showBrowserNotification(notif);
    }
  }, [prefsRef]);
}
