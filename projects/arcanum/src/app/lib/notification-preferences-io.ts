import {
  getNotificationPreferences,
  updateNotificationPreferences,
} from '../api/notifications';
import { type NotificationPreferences } from './notification-types';

/**
 * One ordering domain for every notification-preferences request in the app.
 *
 * Ordering is module-scoped rather than per mount for two reasons. The two
 * editor can unmount with a PUT still in flight. And the notification provider
 * issues its own read at mount, outside any editor's lifetime. Every request
 * carries or returns a full snapshot, so any request left outside this domain
 * can resolve late and silently overwrite newer settings.
 */

/** Monotonic id of the newest write issued; older responses are discarded. */
let latestWriteSeq = 0;
/**
 * Tail of the serialised *write* chain. Links never reject.
 *
 * Only writes extend this tail. Reads await the writes already pending when
 * they start, so they never observe a half-applied save, but they are not
 * appended to it: a read that stalls (the fetch wrapper has no timeout) would
 * otherwise hold back every later PUT application-wide, leaving the optimistic
 * UI looking saved while the server was never contacted.
 */
let writeTail: Promise<void> = Promise.resolve();
/** Newest snapshot any caller has seen, so a remount does not flash empty. */
let cachedPrefs: NotificationPreferences | null = null;

/** Newest snapshot seen by any reader or writer, or `null` before the first. */
export function cachedPreferences(): NotificationPreferences | null {
  return cachedPrefs;
}

/** Test-only: drop the module-scoped ordering state between test cases. */
export function resetPreferencesIoState(): void {
  latestWriteSeq = 0;
  writeTail = Promise.resolve();
  cachedPrefs = null;
}

/** Extend the write tail, keeping the tail itself non-rejecting. */
function enqueueWrite<T>(op: () => Promise<T>): Promise<T> {
  const link = writeTail.then(op);
  writeTail = link.then(() => undefined, () => undefined);
  return link;
}

/** Run after the writes pending right now, without joining the write tail. */
function afterPendingWrites<T>(op: () => Promise<T>): Promise<T> {
  return writeTail.then(op);
}

/**
 * Read preferences behind the writes already pending. Resolves `null` when a
 * write was issued while this read was queued or in flight: that write is newer
 * than anything the read can return, so its snapshot must be dropped rather
 * than applied. Rejects when the request itself failed.
 */
export function readPreferencesOrdered(): Promise<NotificationPreferences | null> {
  const seqAtRead = latestWriteSeq;
  return afterPendingWrites(getNotificationPreferences).then((prefs) => {
    if (seqAtRead !== latestWriteSeq) return null;
    cachedPrefs = prefs;
    return prefs;
  });
}

/** Outcome of a write that joined the shared chain. */
export interface PreferenceWriteOutcome {
  /** Server copy to apply, or `null` when this write was superseded or failed. */
  prefs: NotificationPreferences | null;
  /** True only when this write is still the newest one and it failed. */
  failed: boolean;
}

/**
 * Write preferences through the serialised write tail. A superseded response is
 * dropped, and a superseded failure is reported as `failed: false` because a
 * newer write is already in flight and its outcome is the one the user cares
 * about.
 */
export function writePreferencesOrdered(
  updated: NotificationPreferences,
): Promise<PreferenceWriteOutcome> {
  cachedPrefs = updated;
  const seq = ++latestWriteSeq;
  return enqueueWrite(() => updateNotificationPreferences(updated)).then(
    (result) => {
      if (seq !== latestWriteSeq) return { prefs: null, failed: false };
      cachedPrefs = result;
      return { prefs: result, failed: false };
    },
    () => ({ prefs: null, failed: seq === latestWriteSeq }),
  );
}
