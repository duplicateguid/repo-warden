import { useEffect } from 'react';

/** Whether the app is on screen at all. A document-less host counts as visible. */
export function documentVisible(): boolean {
  return globalThis.document?.visibilityState !== 'hidden';
}

/**
 * Re-run `tick` on an interval, on window focus, and when the app becomes
 * visible again — but never while it is hidden.
 *
 * Three parts, each earning its place. The interval is the cadence. Focus and
 * visibility are what make a backgrounded app cheap instead of merely stale:
 * every tick spent while nobody is looking is a request that can change nothing
 * a reader will see. Coming back is exactly when freshness matters, so returning
 * to the app re-runs `tick` immediately rather than waiting out the remainder of
 * a cadence.
 */
export function useVisibleInterval(tick: () => void, everyMs: number, enabled = true): void {
  useEffect(() => {
    if (!enabled || everyMs <= 0) return undefined;

    const whenVisible = () => {
      if (documentVisible()) tick();
    };
    const interval = globalThis.setInterval(whenVisible, everyMs);
    globalThis.addEventListener('focus', whenVisible);
    globalThis.document?.addEventListener('visibilitychange', whenVisible);
    return () => {
      globalThis.clearInterval(interval);
      globalThis.removeEventListener('focus', whenVisible);
      globalThis.document?.removeEventListener('visibilitychange', whenVisible);
    };
  }, [enabled, everyMs, tick]);
}
