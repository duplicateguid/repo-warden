import { useCallback, useEffect, useRef, useState } from 'react';
import { api, type Familiar, type FamiliarsResponse, type WorktreeState } from '../api/client';
import type { FamiliarGroupBy } from '../components/familiar/familiarRows';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { FAMILIAR_LIVE_EVENTS } from '../lib/familiar-constants';
import type { FamiliarActions } from './familiars/useFamiliarActions';
import { errorMessage } from '../lib/errorMessage';

const DEBOUNCE_MS = 300;
const LOAD_FAILED = 'Failed to load familiars';

/**
 * Everything a Familiars presenter renders from and calls back into. The
 * presenter fetches nothing; the state filter, "Group by" and the selection are
 * the view's.
 */
export interface FamiliarListProps {
  /** Rows in tracked repos, after the state pill and the search. */
  rows: ReadonlyArray<Familiar>;
  /** Sessions in no tracked repo, after the same filters. */
  unattached: ReadonlyArray<Familiar>;
  /** Rows and unattached before the filters, which lineage is read from. */
  allRows: ReadonlyArray<Familiar>;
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
  /** The row whose details are shown; see `useFamiliarSelection`. */
  selectedId?: string;
  onSelect: (row: Familiar) => void;
  /** The rows marked for removal together, once marking has begun. */
  markedIds?: ReadonlySet<string>;
  /** Marks a row or takes its mark; see `useFamiliarSelection`. */
  onToggleMark: (row: Familiar) => void;
  /** Marks these rows instead of the marked ones. */
  onMarkRange: (rows: ReadonlyArray<Familiar>) => void;
  /** The keys of the closed lineage rows, and a way to open or close one. */
  collapsed: ReadonlySet<string>;
  onToggleCollapsed: (row: Familiar) => void;
  /** Whether the page is wide enough for the "Why" column. */
  wide: boolean;
}

/** What a state filter presenter renders from and calls back into. */
export interface FamiliarStateFilterProps {
  /** Rows and unattached after the search, which the counts are of. */
  rows: ReadonlyArray<Familiar>;
  selected: WorktreeState | null;
  onSelect: (state: WorktreeState | null) => void;
}

export interface FamiliarsState {
  /** The last successful response; a failed refresh keeps it. */
  data: FamiliarsResponse | null;
  /** True only once the server has said that Claude Code or Copilot is set up. */
  toolFound: boolean;
  loading: boolean;
  error: string;
  reload: () => void;
}

/**
 * Every live session and linked worktree, refreshed when the server says they
 * changed. Nothing is loaded or returned while the Familiars aspect is disabled.
 */
export function useFamiliars(enabled = true): FamiliarsState {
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
      setError(errorMessage(err, LOAD_FAILED));
    }
    setLoading(false);
  }, []);

  const reload = useCallback(() => {
    if (enabled) void load();
  }, [enabled, load]);

  useEffect(reload, [reload]);
  useLiveRefresh(FAMILIAR_LIVE_EVENTS, reload, { debounceMs: DEBOUNCE_MS, visibilityGated: true });

  const shown = enabled ? data : null;
  return { data: shown, toolFound: shown?.toolFound === true, loading, error, reload };
}
