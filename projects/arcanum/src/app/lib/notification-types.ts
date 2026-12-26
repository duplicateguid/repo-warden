// Notification data model returned by the backend REST and WebSocket APIs.
//
// This file mirrors internal/notification (types.go, preferences.go, digest.go).
// The delivery predicates here MUST stay in lockstep with their Go counterparts:
// shouldDeliver ↔ Preferences.ShouldDeliver, shouldDigest ↔ ShouldDigest,
// shouldDesktopNotify ↔ Preferences.ShouldDesktopNotify. If they drift, a
// notification can be both digested on the server and toasted on the client.

export type Severity = 'info' | 'success' | 'warning' | 'error';

export interface NotificationData {
  id: string;
  type: string;
  severity: Severity;
  title: string;
  detail?: string;
  repoId?: string;
  timestamp: string;
  read: boolean;
  actionUrl?: string;
  metadata?: Record<string, string>;
  /**
   * Internal signal pushed to clients for live UI refresh. Silent notifications
   * are not persisted server-side and must not be shown as toasts or listed in
   * the notification center.
   */
  silent?: boolean;
  /**
   * Shown to the user but not archived. Digest summaries are transient: the
   * notifications they roll up already live in the store, so persisting the
   * summary too would double-count them in the panel.
   */
  transient?: boolean;
}

// --- Categories (mirror notification.AllCategories) ---

export type NotificationCategory =
  | 'refresh'
  | 'security'
  | 'command'
  | 'system';

export const ALL_CATEGORIES: NotificationCategory[] = [
  'refresh', 'security', 'command', 'system',
];

// Mirrors notification.CategoryLabel so digest titles rendered on the server
// read the same as headings rendered here.
const CATEGORY_LABELS: Record<NotificationCategory, string> = {
  refresh: 'Git',
  security: 'Security',
  command: 'Commands',
  system: 'System',
};

/** User-facing notification: an agent session started waiting for the user. */
export const NOTIFICATION_SESSION_WAITING = 'session_waiting';
/**
 * Preference category of NOTIFICATION_SESSION_WAITING. The type name has no
 * "category." prefix, so the category cannot be derived from it. Mirrors
 * familiar.SessionWaitingCategory.
 */
export const SESSION_WAITING_CATEGORY: NotificationCategory = 'system';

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

/** Every severity, least to most prominent. */
const ALL_SEVERITIES: Severity[] = ['info', 'success', 'warning', 'error'];

/** Ladder position, mirroring Go's SeverityRank. Success is off-ladder (-1). */
const SEVERITY_ORDER: Record<string, number> = { info: 0, warning: 1, error: 2 };

/**
 * The severities offered as a min-severity floor. Mirrors
 * notification.AllSeverityFloors, and derived the same way -- a floor is any
 * severity on the ladder -- so the two lists cannot drift apart.
 *
 * Success is absent deliberately: it is a valence, not a magnitude, so it sits
 * on its own axis (CategoryPreference.includeSuccess). Listing it here would
 * make the picker claim success is more severe than info again.
 *
 * This is a client-side constant rather than being read from
 * GET /notifications/metadata, unlike the category list.
 * Those are open sets the backend genuinely owns; the severity ladder is a
 * closed three-value enum that cannot change without a coordinated change to
 * both sides anyway.
 */
export const SEVERITY_FLOORS: Severity[] = ALL_SEVERITIES.filter(
  (s) => (SEVERITY_ORDER[s] ?? -1) >= 0,
);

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
  return (SEVERITY_ORDER[severity] ?? -1) >= (SEVERITY_ORDER[minSeverity] ?? 0);
}

/** Check whether a notification type is in the muted list. */
export function isMutedType(type: string, mutedTypes: readonly string[]): boolean {
  return mutedTypes.includes(type);
}

// --- Digest events (mirror notification.DigestEventType / IsDigest) ---

const DIGEST_SUFFIX = '.digest';

export type DigestWindow = '30s' | '2m' | '5m' | '15m';

export const DIGEST_WINDOWS: DigestWindow[] = ['30s', '2m', '5m', '15m'];

export const DEFAULT_DIGEST_WINDOW: DigestWindow = '2m';

/** Reports whether an event type is a synthetic digest roll-up. */
export function isDigestType(type: string): boolean {
  return type.endsWith(DIGEST_SUFFIX);
}

// --- Preferences (mirror notification.Preferences) ---

export interface CategoryPreference {
  enabled: boolean;
  /** Floor on the info < warning < error ladder. Does not govern success. */
  minSeverity: Severity;
  /** Governs success notifications, which sit on a separate axis from severity. */
  includeSuccess: boolean;
  desktop: boolean;
}

export interface DigestPreference {
  enabled: boolean;
  window: DigestWindow;
  breakOutErrors: boolean;
  includeDesktop: boolean;
}

/** Mirrors notification.CurrentSchemaVersion. */
export const CURRENT_SCHEMA_VERSION = 1;

export interface NotificationPreferences {
  /**
   * Which preference migrations have already been applied server-side.
   *
   * This must be round-tripped intact on every save. The PUT handler decodes
   * into a zero-value Preferences, so a body omitting it arrives as 0 and
   * re-triggers the success-axis migration -- which would force includeSuccess
   * back on for every info-floor category, destroying the one setting the
   * two-axis model exists to make expressible. Declared here so that
   * requirement is typed rather than incidental.
   */
  schemaVersion: number;
  enabled: boolean;
  categories: Record<NotificationCategory, CategoryPreference>;
  /** Fully-qualified event types only, never bare category names. */
  mutedTypes: readonly string[];
  digest: DigestPreference;
  desktopWhenHidden: boolean;
  collapseRepeats: boolean;
}

/** Default per-category contract: on, info floor, desktop off. */
export function defaultCategoryPreferences(): Record<NotificationCategory, CategoryPreference> {
  const out = {} as Record<NotificationCategory, CategoryPreference>;
  for (const cat of ALL_CATEGORIES) {
    out[cat] = { enabled: true, minSeverity: 'info', includeSuccess: true, desktop: false };
  }
  return out;
}

/** Placeholder preferences used only as initial state while the real ones load. */
export function defaultNotificationPreferences(): NotificationPreferences {
  return {
    schemaVersion: CURRENT_SCHEMA_VERSION,
    enabled: true,
    categories: defaultCategoryPreferences(),
    mutedTypes: [],
    digest: {
      enabled: true,
      window: DEFAULT_DIGEST_WINDOW,
      breakOutErrors: true,
      includeDesktop: true,
    },
    desktopWhenHidden: true,
    collapseRepeats: true,
  };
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
  return { enabled: true, minSeverity: 'info', includeSuccess: true, desktop: false };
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

export interface NotificationListResponse {
  notifications: NotificationData[];
  total: number;
  unreadCount: number;
}

/** Format a timestamp as a relative time string. */
export function formatRelativeTime(ts: string): string {
  const now = Date.now();
  const then = new Date(ts).getTime();
  const diffMs = now - then;

  if (diffMs < 0) return 'just now';

  const seconds = Math.floor(diffMs / 1000);
  if (seconds < 60) return 'just now';

  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;

  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;

  const days = Math.floor(hours / 24);
  if (days === 1) return 'Yesterday';
  if (days < 7) return `${days}d ago`;

  const date = new Date(ts);
  return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
}
