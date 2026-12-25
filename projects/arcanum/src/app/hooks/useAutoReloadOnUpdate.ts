import { useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';

export const AUTO_RELOAD_STORAGE_KEY = 'arcanum-auto-reload-on-update';
export const AUTO_RELOAD_CHANGED_EVENT = 'arcanum:auto-reload-changed';
export const DEFAULT_AUTO_RELOAD_COUNTDOWN_MS = 10_000;

/** Reads the user's auto-reload-on-update preference (defaults to enabled). */
export function isAutoReloadEnabled(): boolean {
  try {
    return localStorage.getItem(AUTO_RELOAD_STORAGE_KEY) !== 'false';
  } catch {
    return true;
  }
}

/** Persists the preference and notifies any active hook instances. */
export function setAutoReloadEnabled(enabled: boolean): void {
  try {
    localStorage.setItem(AUTO_RELOAD_STORAGE_KEY, String(enabled));
  } catch {
    // Ignore storage errors and keep the in-memory preference.
  }
  globalThis.dispatchEvent(new CustomEvent(AUTO_RELOAD_CHANGED_EVENT, { detail: enabled }));
}

export interface AutoReloadOptions {
  /** True once the running server reports a newer version than the loaded build. */
  isStale: boolean;
  /**
   * True when a reload would be disruptive (open terminal/dialog/pane or an
   * in-flight action). Reload is deferred until this clears.
   */
  busy: boolean;
  /** Reload immediately when an application workflow requires fresh state. */
  forceReload?: boolean;
  /** Countdown before reload when the tab is visible. Default 10s. */
  countdownMs?: number;
  /** Injectable reload for testing. Defaults to globalThis.location.reload. */
  reload?: () => void;
}

/**
 * Automatically reloads the page after `arc` updates, with guardrails:
 * - only when the user preference is enabled (unless `forceReload` is set),
 * - only once the server is healthy on the new version (`isStale`),
 * - never while a reload would be disruptive (`busy`),
 * - immediately when the tab is hidden (or when forced), otherwise after a
 *   cancellable countdown.
 *
 * The `UpdateBanner` remains as the always-available manual fallback.
 */
export function useAutoReloadOnUpdate({
  isStale,
  busy,
  forceReload = false,
  countdownMs = DEFAULT_AUTO_RELOAD_COUNTDOWN_MS,
  reload,
}: AutoReloadOptions): void {
  const [enabled, setEnabled] = useState(isAutoReloadEnabled);
  const cancelledRef = useRef(false);
  const timerRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const toastIdRef = useRef<string | number | null>(null);

  // Track preference changes from the settings dialog and other tabs.
  useEffect(() => {
    const sync = () => setEnabled(isAutoReloadEnabled());
    globalThis.addEventListener(AUTO_RELOAD_CHANGED_EVENT, sync);
    globalThis.addEventListener('storage', sync);
    return () => {
      globalThis.removeEventListener(AUTO_RELOAD_CHANGED_EVENT, sync);
      globalThis.removeEventListener('storage', sync);
    };
  }, []);

  // Reset the cancellation latch once the update has been dealt with.
  useEffect(() => {
    if (!isStale) cancelledRef.current = false;
  }, [isStale]);

  useEffect(() => {
    const doReload = reload ?? (() => globalThis.location.reload());

    const clear = () => {
      if (timerRef.current) {
        clearTimeout(timerRef.current);
        timerRef.current = undefined;
      }
      if (toastIdRef.current !== null) {
        toast.dismiss(toastIdRef.current);
        toastIdRef.current = null;
      }
    };

    if (!isStale || busy) {
      clear();
      return clear;
    }

    if (!forceReload && (!enabled || cancelledRef.current)) {
      clear();
      return clear;
    }

    if (forceReload || (typeof document !== 'undefined' && document.hidden)) {
      doReload();
      return clear;
    }

    toastIdRef.current = toast.info('Update ready', {
      description: 'Reloading shortly to apply the new version.',
      duration: countdownMs,
      action: {
        label: 'Not now',
        onClick: () => { cancelledRef.current = true; clear(); },
      },
    });
    timerRef.current = setTimeout(() => {
      if (!cancelledRef.current) doReload();
    }, countdownMs);

    return clear;
  }, [enabled, isStale, busy, forceReload, countdownMs, reload]);
}
