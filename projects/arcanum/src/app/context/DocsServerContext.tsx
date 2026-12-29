import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { toast } from 'sonner';
import { api, type DocsState } from '../api/client';
import { trackFeature } from '../lib/usageTracking';
import { errorMessage } from '../lib/errorMessage';
import { useVisibleInterval } from '../hooks/useVisibleInterval';

/** How often to ask while hugo is still starting, and otherwise. */
export const DOCS_POLL_STARTING_MS = 1000;
export const DOCS_POLL_IDLE_MS = 15000;

const STOPPED: DocsState = { status: 'stopped' };

export interface DocsServer {
  state: DocsState;
  /** Serve this repo's docs; whatever was being served is stopped first. */
  start: (repoId: string) => Promise<void>;
  stop: () => Promise<void>;
}

const NOOP_SERVER: DocsServer = {
  state: STOPPED,
  start: async () => {},
  stop: async () => {},
};

const DocsServerContext = createContext<DocsServer>(NOOP_SERVER);

const STATE_FIELDS: Record<keyof DocsState, true> = { status: true, repoId: true, repoName: true, url: true, error: true };

/** Whether two answers say the same, although each poll builds a new object. */
export function sameDocsState(a: DocsState, b: DocsState): boolean {
  return (Object.keys(STATE_FIELDS) as (keyof DocsState)[]).every((field) => a[field] === b[field]);
}

/** Tell the user once when a docs server that was coming up or running fails. */
function announceFailure(previous: DocsState, next: DocsState): void {
  if (next.status !== 'failed' || previous.status === 'failed') return;
  toast.error(`Docs for ${next.repoName ?? 'the repository'} failed: ${next.error ?? 'hugo exited'}`);
}

/**
 * Tracks the single docs server arc runs. The state is polled, quickly while
 * hugo is starting and slowly otherwise, so every open tab agrees on what is
 * being served and the Stop button is always current. A hidden tab does not
 * poll; it catches up when it is shown again.
 */
export function DocsServerProvider({ children }: Readonly<{ children: ReactNode }>) {
  const [state, setState] = useState<DocsState>(STOPPED);
  const latest = useRef(state);

  const apply = useCallback((next: DocsState) => {
    // Every card reads this state, so an answer that says nothing new is dropped.
    if (sameDocsState(latest.current, next)) return;
    announceFailure(latest.current, next);
    latest.current = next;
    setState(next);
  }, []);

  const refresh = useCallback(async () => {
    try {
      apply(await api.getDocsStatus());
    } catch {
      // A missed poll is not worth a message; the next one will catch up.
    }
  }, [apply]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  useVisibleInterval(refresh, state.status === 'starting' ? DOCS_POLL_STARTING_MS : DOCS_POLL_IDLE_MS);

  const start = useCallback(async (repoId: string) => {
    try {
      trackFeature('Docs server started');
      apply(await api.startDocs(repoId));
    } catch (err) {
      toast.error(`Could not start docs: ${errorMessage(err)}`);
    }
  }, [apply]);

  const stop = useCallback(async () => {
    try {
      apply(await api.stopDocs());
    } catch (err) {
      toast.error(`Could not stop docs: ${errorMessage(err)}`);
    }
  }, [apply]);

  const value = useMemo(() => ({ state, start, stop }), [state, start, stop]);
  return <DocsServerContext.Provider value={value}>{children}</DocsServerContext.Provider>;
}

/** The docs server; outside a provider it reports stopped and does nothing. */
export function useDocsServer(): DocsServer {
  return useContext(DocsServerContext);
}
