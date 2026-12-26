import { useCallback, useEffect, useRef, useState } from 'react';
import { api, NOTIFICATION_FAMILIAR_CHANGED, type Familiar, type FamiliarsResponse } from '../api/client';
import type { FamiliarGroupBy } from '../components/familiar/familiarRows';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import type { FamiliarActions } from './useFamiliarActions';

const LIVE_EVENTS = [NOTIFICATION_FAMILIAR_CHANGED];
const DEBOUNCE_MS = 300;
const LOAD_FAILED = 'Failed to load familiars';

/**
 * Everything a Familiars presenter renders from and calls back into. The
 * presenter fetches nothing; the filter pills and "Group by" are the view's.
 */
export interface FamiliarListProps {
  /** Rows in tracked repos, after the state pill and the search. */
  rows: ReadonlyArray<Familiar>;
  /** Sessions in no tracked repo, after the same filters. */
  unattached: ReadonlyArray<Familiar>;
  /** See `familiarGroups`. */
  groupBy: FamiliarGroupBy;
  /** Rows and unattached before the filters, to tell "none" from "none match". */
  totalCount: number;
  /** False once loaded from a server without a session registry. */
  available: boolean;
  loading: boolean;
  /** Why the last load failed; empty when it succeeded. */
  error: string;
  onRetry: () => void;
  actions: FamiliarActions;
}

export interface FamiliarsState {
  /** The last successful response; a failed refresh keeps it. */
  data: FamiliarsResponse | null;
  /** True only once the server has said that there is a session registry. */
  available: boolean;
  loading: boolean;
  error: string;
  reload: () => void;
}

/** Every live session and linked worktree, refreshed when the server says they changed. */
export function useFamiliars(): FamiliarsState {
  const [data, setData] = useState<FamiliarsResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  // Only the newest request may publish, so a slow one cannot undo a later one.
  const latest = useRef(0);

  const load = useCallback(async () => {
    const request = ++latest.current;
    try {
      const response = await api.listFamiliars();
      if (request !== latest.current) return;
      setData(response);
      setError('');
    } catch (err) {
      if (request !== latest.current) return;
      setError(err instanceof Error ? err.message : LOAD_FAILED);
    }
    setLoading(false);
  }, []);

  const reload = useCallback(() => { void load(); }, [load]);

  useEffect(reload, [reload]);
  useLiveRefresh(LIVE_EVENTS, reload, { debounceMs: DEBOUNCE_MS, visibilityGated: true });

  return { data, available: data?.available === true, loading, error, reload };
}
