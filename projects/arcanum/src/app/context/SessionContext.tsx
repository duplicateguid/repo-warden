import React, { createContext, useCallback, useContext, useMemo, useReducer } from 'react';
import { api, type RepoSession, type SessionEntry } from '../api/client';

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
  /** Load recent entries from the backend (or return cache if already loaded) */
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

  const loadSession = useCallback(
    async (repoID: string, forceRefresh = false) => {
      if (!forceRefresh && state.sessions[repoID]) return;
      if (state.loading.has(repoID)) return;

      dispatch({ type: 'LOAD_START', repoID });
      try {
        const session = await api.getRecentSession(repoID);
        dispatch({ type: 'LOAD_SUCCESS', repoID, session });
      } catch {
        dispatch({ type: 'LOAD_ERROR', repoID });
      }
    },
    [state.sessions, state.loading],
  );

  const loadFullSession = useCallback(
    async (repoID: string) => {
      dispatch({ type: 'LOAD_START', repoID });
      try {
        const session = await api.getSession(repoID);
        dispatch({ type: 'LOAD_SUCCESS', repoID, session });
      } catch {
        dispatch({ type: 'LOAD_ERROR', repoID });
      }
    },
    [],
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
    dispatch({ type: 'CLEAR', repoID });
  }, []);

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

/** Hook to access session state and actions for a given repo. */
export function useSession(repoID: string) {
  const ctx = useContext(SessionContext);
  if (!ctx) throw new Error('useSession must be used within SessionProvider');

  return {
    session: ctx.getSession(repoID),
    isLoading: ctx.isLoading(repoID),
    loadSession: (forceRefresh?: boolean) => ctx.loadSession(repoID, forceRefresh),
    loadFullSession: () => ctx.loadFullSession(repoID),
    appendEntry: (entry: SessionEntry) => ctx.appendEntry(repoID, entry),
    clearSession: () => ctx.clearSession(repoID),
  };
}
