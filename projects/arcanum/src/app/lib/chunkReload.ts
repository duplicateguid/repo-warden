const PRELOAD_ERROR_EVENT = 'vite:preloadError';
const LAST_RELOAD_KEY = 'arcanum-chunk-reload-at';
const RELOAD_COOLDOWN_MS = 30_000;

/**
 * Reload once when a code-split chunk fails to load.
 *
 * The UI is embedded in the server binary, so after an update the previous
 * build's chunk files no longer exist; a lazily imported view would otherwise
 * reject and unmount the whole tree. A reload picks up the new index and its
 * chunks. The cooldown stops a genuinely broken deploy from reloading in a loop.
 */
export function installChunkReload(now: () => number = Date.now): () => void {
  const onError = (event: Event) => {
    const last = Number(globalThis.sessionStorage?.getItem(LAST_RELOAD_KEY) ?? 0);
    if (now() - last < RELOAD_COOLDOWN_MS) return;
    event.preventDefault();
    globalThis.sessionStorage?.setItem(LAST_RELOAD_KEY, String(now()));
    globalThis.location.reload();
  };
  globalThis.addEventListener(PRELOAD_ERROR_EVENT, onError);
  return () => globalThis.removeEventListener(PRELOAD_ERROR_EVENT, onError);
}
