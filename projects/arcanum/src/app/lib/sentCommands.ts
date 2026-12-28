import type { Location } from 'react-router';

const SENT_PREFIX = 'arcanum-sent-command:';

/**
 * Whether the browser is on this history entry. The router's location can trail
 * it: a page stays on screen while the code of the next one loads.
 */
export function isCurrentHistoryEntry(location: Location): boolean {
  return globalThis.history.state?.key === location.key;
}

/** Remembers, for this browser tab, that the command in this history entry was sent. */
export function markCommandSent(location: Location): void {
  globalThis.sessionStorage?.setItem(SENT_PREFIX + location.key, '1');
}

export function wasCommandSent(location: Location): boolean {
  return globalThis.sessionStorage?.getItem(SENT_PREFIX + location.key) != null;
}
