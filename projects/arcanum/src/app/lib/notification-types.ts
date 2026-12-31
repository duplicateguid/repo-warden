// The notification rules of the dashboard. The types, lists, labels and default
// preferences are generated from internal/notification.
//
// The delivery predicates here MUST stay in lockstep with their Go counterparts:
// shouldDeliver ↔ Preferences.ShouldDeliver, shouldDigest ↔ ShouldDigest,
// shouldDesktopNotify ↔ Preferences.ShouldDesktopNotify. If they drift, a
// notification can be both digested on the server and toasted on the client.
import type { CategoryPreference, NotificationCategory, NotificationData, NotificationPreferences } from '../api/generated/notifications';
import {
  ALL_CATEGORIES,
  CATEGORY_LABELS,
  DIGEST_SUFFIX,
  NOTIFICATION_SESSION_WAITING,
  SESSION_WAITING_CATEGORY,
  SEVERITY_FLOORS,
  defaultNotificationPreferences,
} from '../api/generated/notificationValues';

export type {
  CategoryPreference,
  DigestPreference,
  DigestWindow,
  NotificationCategory,
  NotificationData,
  NotificationListResponse,
  NotificationPreferences,
  Severity,
} from '../api/generated/notifications';
export {
  ALL_CATEGORIES,
  CURRENT_SCHEMA_VERSION,
  DEFAULT_DIGEST_WINDOW,
  DIGEST_WINDOWS,
  NOTIFICATION_JOB_ENDED,
  NOTIFICATION_REBASE_HANDED_OVER,
  NOTIFICATION_REBASE_RESOLVED,
  NOTIFICATION_REBASE_ROLLED_BACK,
  NOTIFICATION_SESSION_WAITING,
  SESSION_WAITING_CATEGORY,
  SEVERITY_FLOORS,
  defaultNotificationPreferences,
} from '../api/generated/notificationValues';

/**
 * Type of the message this client broadcasts to itself when the notifications
 * socket is connected again. Events sent in between are lost, so whatever they
 * would have refreshed has to be refetched. The server never sends it.
 */
export const NOTIFICATIONS_RECONNECTED = 'reconnected';

// --- Categories ---

function isKnownCategory(value: string): value is NotificationCategory {
  return (ALL_CATEGORIES as string[]).includes(value);
}

/**
 * Extract the category prefix from a notification type
 * (e.g. "security.scan.complete" → "security"), or null if it names no category
 * this build knows about. `session_waiting` has no prefix and belongs to
 * "system".
 *
 * Unknown prefixes are not folded into "system". Go's ShouldDeliver drops them,
 * so filing a stale `cluster.*` row under System would show the user something
 * the server has already decided does not exist.
 */
export function getCategoryFromType(type: string): NotificationCategory | null {
  // The one type named without a category prefix; the server files it the same way.
  if (type === NOTIFICATION_SESSION_WAITING) return SESSION_WAITING_CATEGORY;
  const prefix = type.split('.')[0];
  return isKnownCategory(prefix) ? prefix : null;
}

/** Human-readable label for a category. */
export function getCategoryLabel(cat: NotificationCategory): string {
  return CATEGORY_LABELS[cat] ?? cat;
}

// --- Severity ordering (mirror notification.SeverityRank) ---
//
// Go additionally has SeverityPriority, the all-four prominence ordering used to
// pick a digest window's headline severity. It has no mirror here on purpose:
// digest roll-ups are assembled server-side, so the client never needs to rank
// success against info.

/** Ladder position, as Go's SeverityRank: -1 for success, which is off-ladder, and for an unknown one. */
function severityRank(severity: string): number {
  return (SEVERITY_FLOORS as string[]).indexOf(severity);
}

/**
 * Check whether a notification meets the minimum severity threshold.
 *
 * Success never reaches here -- shouldDeliver short-circuits it to
 * includeSuccess first -- but it would correctly fail every floor if it did,
 * since it is off-ladder.
 */
export function meetsSeverity(severity: string, minSeverity: string): boolean {
  // An unrecognised severity ranks -1, mirroring Go's SeverityRank, so it fails
  // every floor rather than passing the lowest one.
  return severityRank(severity) >= Math.max(severityRank(minSeverity), 0);
}

/** Check whether a notification type is in the muted list. */
export function isMutedType(type: string, mutedTypes: readonly string[]): boolean {
  return mutedTypes.includes(type);
}

// --- Digest events (mirror notification.IsDigest) ---

/** Reports whether an event type is a synthetic digest roll-up. */
export function isDigestType(type: string): boolean {
  return type.endsWith(DIGEST_SUFFIX);
}

// --- Preferences ---

/** Default per-category contract: on, info floor, desktop off. */
export function defaultCategoryPreferences(): Record<NotificationCategory, CategoryPreference> {
  return defaultNotificationPreferences().categories;
}

function categoryPreference(
  prefs: NotificationPreferences,
  cat: NotificationCategory | null,
): CategoryPreference | null {
  if (cat === null) return null;
  const cp = prefs.categories?.[cat];
  if (cp) return cp;
  // A category the stored config predates falls back to the default contract,
  // matching the Go categoryPreference resolver.
  return defaultCategoryPreferences()[cat];
}

/**
 * Mirror of notification.Preferences.ShouldDeliver: master toggle, per-type
 * mute and category contract before the
 * severity floor. Digest events skip the per-event and severity checks because
 * they summarise notifications that already passed them.
 */
export function shouldDeliver(prefs: NotificationPreferences, notif: NotificationData): boolean {
  if (!prefs.enabled) return false;
  if (isMutedType(notif.type, prefs.mutedTypes)) return false;

  const cat = getCategoryFromType(notif.type);
  const cp = categoryPreference(prefs, cat);
  if (!cp?.enabled) return false;
  if (isDigestType(notif.type)) return true;
  if (notif.severity === 'success') return cp.includeSuccess;
  return meetsSeverity(notif.severity, cp.minSeverity);
}

/** Mirror of notification.Preferences.ShouldDesktopNotify. */
export function shouldDesktopNotify(prefs: NotificationPreferences, notif: NotificationData): boolean {
  if (!shouldDeliver(prefs, notif)) return false;
  const cp = categoryPreference(prefs, getCategoryFromType(notif.type));
  return !!cp && cp.desktop;
}

/**
 * Mirror of notification.ShouldDigest. A notification that would be digested on
 * the server must have its per-event toast suppressed on the client, otherwise
 * it would be both digested and toasted.
 */
export function shouldDigest(prefs: NotificationPreferences, notif: NotificationData): boolean {
  if (!prefs.digest.enabled || notif.silent || isDigestType(notif.type)) return false;
  // A session waiting for the user is always delivered on its own: held back
  // for a digest window, it would tell them too late.
  if (notif.type === NOTIFICATION_SESSION_WAITING) return false;
  if (prefs.digest.breakOutErrors && notif.severity === 'error') return false;
  return shouldDeliver(prefs, notif);
}
