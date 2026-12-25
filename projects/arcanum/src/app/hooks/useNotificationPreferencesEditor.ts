import { useCallback, useEffect, useState } from 'react';
import { toast } from 'sonner';
import { type NotificationPreferences } from '../lib/notification-types';
import {
  cachedPreferences,
  readPreferencesOrdered,
  resetPreferencesIoState,
  writePreferencesOrdered,
} from '../lib/notification-preferences-io';
import { useNotificationContext } from '../context/NotificationContext';

const SAVE_FAILED_MESSAGE = 'Failed to save notification preferences';

/**
 * Test-only: drop the module-scoped read/write ordering between test cases.
 * Kept here because that ordering used to live in this module and callers still
 * reach for it by this name.
 */
export function resetNotificationPreferencesEditorState(): void {
  resetPreferencesIoState();
}

export interface NotificationPreferencesEditor {
  prefs: NotificationPreferences | null;
  loading: boolean;
  /** Set when preferences could not be loaded, so the editor refuses to render. */
  error: boolean;
  /** Apply an update optimistically and persist it, reconciling with the server. */
  save: (updated: NotificationPreferences) => void;
}

/**
 * Loads the notification preferences and exposes an optimistic save that keeps
 * the live notification hook (via context) in step. Every request goes through the
 * shared ordering domain in `notification-preferences-io`, which the provider's
 * mount-time read joins too.
 */
export function useNotificationPreferencesEditor(): NotificationPreferencesEditor {
  const [prefs, setPrefs] = useState<NotificationPreferences | null>(cachedPreferences);
  const [loading, setLoading] = useState(cachedPreferences() === null);
  const [error, setError] = useState(false);
  const { updatePreferences: sync } = useNotificationContext();

  useEffect(() => {
    let cancelled = false;
    readPreferencesOrdered()
      .then((p) => {
        // `null` means a save superseded this read, so its snapshot is stale.
        if (cancelled || p === null) return;
        setPrefs(p);
        setError(false);
        // This read is guaranteed not to be superseded (the guard above would
        // have returned already), so it's safe to forward it to the live
        // notification context. Without this, a provider mount-time read that
        // failed leaves `loadedPrefs` null, and delivery keeps failing open
        // even after this editor loads the real policy.
        sync(p);
      })
      // Deliberately not falling back to defaults: saving a fabricated object
      // could overwrite the real configuration because a fetch blipped.
      .catch(() => { if (!cancelled) setError(true); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [sync]);

  const save = useCallback((updated: NotificationPreferences) => {
    // Optimistic: reflect the change in this editor and the live hook at once,
    // then reconcile with the normalised copy the server returns.
    setPrefs(updated);
    sync(updated);

    writePreferencesOrdered(updated).then(({ prefs: result, failed }) => {
      if (failed) {
        toast.error(SAVE_FAILED_MESSAGE);
        return;
      }
      if (!result) return;
      setPrefs(result);
      sync(result);
    });
  }, [sync]);

  return { prefs, loading, error, save };
}
