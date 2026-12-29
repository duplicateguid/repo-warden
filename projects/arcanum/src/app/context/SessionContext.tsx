import React, { createContext, useCallback, useContext, useMemo, useReducer, useRef } from 'react';
import { api, type RepoSession, type SessionEntry } from '../api/client';

// --- Retry policy ---

/** Wait after the first failed load; each further failure doubles it. */
export const RETRY_BASE_MS = 5_000;
/** Longest wait between attempts on an endpoint that keeps failing. */
export const RETRY_MAX_MS = 300_000;

interface Failure {
  attempts: number;
  retryAt: number;
}

function nextFailure(previous: Failure | undefined): Failure {
  const attempts = (previous?.attempts ?? 0) + 1;
  const delay = Math.min(RETRY_BASE_MS * 2 ** (attempts - 1), RETRY_MAX_MS);
  return { attempts, retryAt: Date.now() + delay };
}

// --- State shape ---

interface SessionState {
  /** Cached sessions keyed by repo ID */
  sessions: Record<string, RepoSession>;
  /** Repos currently being fetched */
  loading: Set<string>;
}

// --- Actions ---

type SessionAction =
  | { type: 'LOAD_START'; repoID: string }
  | { type: 'LOAD_SUCCESS'; repoID: string; session: RepoSession }
  | { type: 'LOAD_ERROR'; repoID: string }
  | { type: 'APPEND_ENTRY'; repoID: string; entry: SessionEntry }
  | { type: 'CLEAR'; repoID: string };

function sessionReducer(state: SessionState, action: SessionAction): SessionState {
  switch (action.type) {
    case 'LOAD_START': {
      const loading = new Set(state.loading);
      loading.add(action.repoID);
      return { ...state, loading };
    }
    case 'LOAD_SUCCESS': {
      const loading = new Set(state.loading);
      loading.delete(action.repoID);
      return {
        ...state,
        loading,
        sessions: { ...state.sessions, [action.repoID]: action.session },
      };
    }
    case 'LOAD_ERROR': {
      const loading = new Set(state.loading);
      loading.delete(action.repoID);
      return { ...state, loading };
    }
    case 'APPEND_ENTRY': {
      const existing = state.sessions[action.repoID];
      if (!existing) return state;
      // A load that finished after the command did already has its entry.
      if (existing.entries?.some(e => e.id === action.entry.id)) return state;
      return {
        ...state,
        sessions: {
          ...state.sessions,
          [action.repoID]: {
            ...existing,
            entries: [...(existing.entries || []), action.entry],
            updated_at: new Date().toISOString(),
          },
        },
      };
    }
    case 'CLEAR':
      return {
        ...state,
        sessions: {
          ...state.sessions,
          [action.repoID]: {
            repo_path: state.sessions[action.repoID]?.repo_path ?? '',
            repo_id: action.repoID,
            entries: [],
            updated_at: new Date().toISOString(),
          },
        },
      };
    default:
      return state;
  }
}

// --- Context ---

interface SessionContextValue {
  /** Get the cached session for a repo (may be undefined if not loaded yet) */
  getSession: (repoID: string) => RepoSession | undefined;
  /** Whether a session is currently loading */
  isLoading: (repoID: string) => boolean;
  /**
   * Load recent entries from the backend (or return cache if already loaded).
   * After a failure, calls do nothing until the retry wait is over, unless forced.
   */
  loadSession: (repoID: string, forceRefresh?: boolean) => Promise<void>;
  /** Load full session history (for scroll-up) */
  loadFullSession: (repoID: string) => Promise<void>;
  /** Append an entry to the local cache (backend persists separately) */
  appendEntry: (repoID: string, entry: SessionEntry) => void;
  /** Clear session for a repo (calls backend DELETE) */
  clearSession: (repoID: string) => Promise<void>;
}

const SessionContext = createContext<SessionContextValue | null>(null);

const initialState: SessionState = { sessions: {}, loading: new Set() };

export function SessionProvider({ children }: Readonly<{ children: React.ReactNode }>) {
  const [state, dispatch] = useReducer(sessionReducer, initialState);

  const getSession = useCallback(
    (repoID: string) => state.sessions[repoID],
    [state.sessions],
  );

  const isLoading = useCallback(
    (repoID: string) => state.loading.has(repoID),
    [state.loading],
  );

  // Refs rather than state, so that the loaders below never change identity:
  // consumers call them from effects, and a new identity re-runs the effect.
  const cached = useRef(new Set<string>());
  const inFlight = useRef(new Set<string>());
  const failures = useRef(new Map<string, Failure>());

  const markCached = useCallback((repoID: string) => {
    cached.current.add(repoID);
    failures.current.delete(repoID);
  }, []);

  const fetchSession = useCallback(
    async (repoID: string, request: () => Promise<RepoSession>) => {
      inFlight.current.add(repoID);
      dispatch({ type: 'LOAD_START', repoID });
      try {
        const session = await request();
        markCached(repoID);
        dispatch({ type: 'LOAD_SUCCESS', repoID, session });
      } catch {
        failures.current.set(repoID, nextFailure(failures.current.get(repoID)));
        dispatch({ type: 'LOAD_ERROR', repoID });
      } finally {
        inFlight.current.delete(repoID);
      }
    },
    [markCached],
  );

  const loadSession = useCallback(
    async (repoID: string, forceRefresh = false) => {
      if (inFlight.current.has(repoID)) return;
      if (!forceRefresh) {
        if (cached.current.has(repoID)) return;
        if (Date.now() < (failures.current.get(repoID)?.retryAt ?? 0)) return;
      }
      await fetchSession(repoID, () => api.getRecentSession(repoID));
    },
    [fetchSession],
  );

  const loadFullSession = useCallback(
    (repoID: string) => fetchSession(repoID, () => api.getSession(repoID)),
    [fetchSession],
  );

  const appendEntry = useCallback((repoID: string, entry: SessionEntry) => {
    dispatch({ type: 'APPEND_ENTRY', repoID, entry });
  }, []);

  const clearSession = useCallback(async (repoID: string) => {
    try {
      await api.clearSession(repoID);
    } catch {
      // best-effort
    }
    markCached(repoID);
    dispatch({ type: 'CLEAR', repoID });
  }, [markCached]);

  const value = useMemo<SessionContextValue>(() => ({
    getSession,
    isLoading,
    loadSession,
    loadFullSession,
    appendEntry,
    clearSession,
  }), [getSession, isLoading, loadSession, loadFullSession, appendEntry, clearSession]);

  return (
    <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
  );
}

/**
 * Hook to access session state and actions for a given repo. The returned
 * functions keep their identity until the repo changes.
 */
export function useSession(repoID: string) {
  const ctx = useContext(SessionContext);
  if (!ctx) throw new Error('useSession must be used within SessionProvider');
  const { loadSession, loadFullSession, appendEntry, clearSession } = ctx;

  return {
    session: ctx.getSession(repoID),
    isLoading: ctx.isLoading(repoID),
    loadSession: useCallback(
      (forceRefresh?: boolean) => loadSession(repoID, forceRefresh),
      [loadSession, repoID],
    ),
    loadFullSession: useCallback(() => loadFullSession(repoID), [loadFullSession, repoID]),
    appendEntry: useCallback(
      (entry: SessionEntry) => appendEntry(repoID, entry),
      [appendEntry, repoID],
    ),
    clearSession: useCallback(() => clearSession(repoID), [clearSession, repoID]),
  };
}
