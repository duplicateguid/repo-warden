import { useEffect } from 'react';
import { api } from '../../api/client';

/** How often the server is asked whether a clear has ended. */
export const CLEARING_POLL_MS = 2000;

export type SavedFixState = NonNullable<Awaited<ReturnType<typeof api.getSecurityFixState>>>;

/**
 * While the server clears the last fix, asks for its state until it says
 * something else, and hands that to `onEnded`. An answer that cannot be read is
 * asked for again.
 */
export function useClearingWatch(repoId: string, clearing: boolean, onEnded: (state: SavedFixState) => void): void {
  useEffect(() => {
    if (!clearing) return;
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;

    const ask = async () => {
      const state = await api.getSecurityFixState(repoId).catch(() => null);
      if (stopped) return;
      if (state && state.status !== 'clearing') onEnded(state);
      else timer = setTimeout(ask, CLEARING_POLL_MS);
    };
    timer = setTimeout(ask, CLEARING_POLL_MS);

    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [repoId, clearing, onEnded]);
}
