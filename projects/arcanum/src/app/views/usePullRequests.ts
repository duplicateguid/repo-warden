import { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import { toast } from 'sonner';
import { api, type SearchPRInfo, type BulkPRTarget, type PRDisplayFields, type PRLayout } from '../api/client';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { DEFAULT_DISPLAY_FIELDS, isDependabotPR } from '../components/pr/PRRows';
import { errorMessage } from '../lib/errorMessage';

const HIDE_FAILING_KEY = 'arcanum-pr-hide-failing';

export type BulkPRAction = 'auto-approve' | 'auto-complete';

/**
 * Everything a pull request list presenter renders from and calls back into.
 * The presenter fetches nothing; view state of its own (chips, grouping) stays
 * in the presenter.
 */
export interface PullRequestListProps {
  /** The pull requests to list: after the search, hide-failing and Dependabot filters. */
  prs: readonly SearchPRInfo[];
  /** How many there are before those filters, to tell "none" from "none match". */
  totalCount: number;
  loading: boolean;
  /** Why the last load failed; empty when it succeeded. */
  error: string;
  /** Which fields the user wants shown, with the defaults filled in. */
  displayFields: PRDisplayFields;
  /** Whether rows show the body snippet. */
  expandedView: boolean;
  /** The configured `pr_layout`; a skin with its own layout ignores it. */
  layout: PRLayout;
  /** Whether the signed-in user opened the pull request. */
  isMine: (pr: SearchPRInfo) => boolean;
  hideFailing: boolean;
  onToggleHideFailing: () => void;
  /** Whether Dependabot has any open pull request, so its filter is worth offering. */
  hasDependabot: boolean;
  dependabotOnly: boolean;
  /** Turning it on also selects Dependabot's passing pull requests. */
  onToggleDependabotOnly: () => void;
  isSelected: (pr: SearchPRInfo) => boolean;
  /** Counts every selection, including pull requests a filter has hidden. */
  selectedCount: number;
  onToggle: (pr: SearchPRInfo) => void;
  bulkLoading: boolean;
  /**
   * Act on the selected pull requests among `among` (default `prs`). A presenter
   * that filters further passes what it shows, so nothing hidden is acted on.
   */
  onBulkAction: (action: BulkPRAction, among?: readonly SearchPRInfo[]) => void;
  /** Reload, bypassing the server's cache. */
  onRefresh: () => void;
  /** Reload after a failure. */
  onRetry: () => void;
}

const prKey = (pr: SearchPRInfo) => `${pr.repoFullName}#${pr.number}`;

function matchesQuery(pr: SearchPRInfo, query: string): boolean {
  return [pr.title, pr.repoFullName, pr.author, pr.headBranch, `#${pr.number}`].some((field) =>
    field.toLowerCase().includes(query),
  );
}

function bulkSummary(action: BulkPRAction, succeeded: number): string {
  const verb = action === 'auto-approve' ? 'Approved' : 'Auto-merge set for';
  return `${verb} ${succeeded} PR${succeeded === 1 ? '' : 's'}`;
}

function useAssignedPRs() {
  const [prs, setPrs] = useState<SearchPRInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  // Only the newest request may publish, so a slow one cannot undo a later one.
  const latest = useRef(0);
  // The newest forced request while it is in flight. Cached loads are
  // skipped meanwhile, so they cannot replace the refresh the user asked for.
  const forced = useRef<number | null>(null);

  const fetchPRs = useCallback(async (refresh?: boolean) => {
    if (!refresh && forced.current !== null) return;
    const request = ++latest.current;
    if (refresh) forced.current = request;
    setLoading(true);
    setError('');
    try {
      const result = await api.listAssignedPRs(refresh);
      if (request !== latest.current) return;
      setPrs(result.prs ?? []);
    } catch (err) {
      if (request !== latest.current) return;
      setError(errorMessage(err, 'Failed to load PRs'));
    }
    forced.current = null;
    setLoading(false);
  }, []);

  useEffect(() => {
    fetchPRs();
  }, [fetchPRs]);

  useLiveRefresh(
    ['refresh.pr.complete'],
    () => { void fetchPRs(); },
    { debounceMs: 300, visibilityGated: true },
  );

  return { prs, loading, error, fetchPRs };
}

function useDisplaySettings() {
  const [displayFields, setDisplayFields] = useState(DEFAULT_DISPLAY_FIELDS);
  const [expandedView, setExpandedView] = useState(false);
  const [layout, setLayout] = useState<PRLayout>('current');

  useEffect(() => {
    api.getConfig().then(cfg => {
      if (cfg.pr_display) setDisplayFields(cfg.pr_display);
      if (cfg.pr_expanded_view !== undefined) setExpandedView(cfg.pr_expanded_view);
      if (cfg.pr_layout) setLayout(cfg.pr_layout);
    }).catch(() => {});
  }, []);

  return { displayFields, expandedView, layout };
}

function useFilters(prs: SearchPRInfo[], searchQuery: string) {
  const [hideFailing, setHideFailing] = useState(() =>
    localStorage.getItem(HIDE_FAILING_KEY) === 'true',
  );
  const [dependabotOnly, setDependabotOnly] = useState(false);

  const filtered = useMemo(() => {
    let result = prs;
    if (hideFailing) result = result.filter(pr => pr.checkStatus !== 'fail');
    if (dependabotOnly) result = result.filter(isDependabotPR);
    if (searchQuery.trim()) {
      const q = searchQuery.toLowerCase();
      result = result.filter(pr => matchesQuery(pr, q));
    }
    return result;
  }, [prs, searchQuery, hideFailing, dependabotOnly]);

  const onToggleHideFailing = () => {
    const next = !hideFailing;
    setHideFailing(next);
    localStorage.setItem(HIDE_FAILING_KEY, String(next));
  };

  return { filtered, hideFailing, onToggleHideFailing, dependabotOnly, setDependabotOnly };
}

/**
 * No API names the signed-in user, but the server marks a pull request as
 * `author` when it was found by `author:@me`. A pull request found by more than
 * one search keeps the earlier role (reviewer, then assignee), so the login read
 * from any `author` row also catches the user's own self-assigned ones.
 */
function useIsMine(prs: SearchPRInfo[]) {
  const login = prs.find(pr => pr.role === 'author')?.author;
  return useCallback((pr: SearchPRInfo) => pr.role === 'author' || pr.author === login, [login]);
}

function useSelection() {
  const [selected, setSelected] = useState<Set<string>>(new Set());

  const onToggle = (pr: SearchPRInfo) => {
    setSelected(prev => {
      const next = new Set(prev);
      const key = prKey(pr);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const selectOnly = (prs: readonly SearchPRInfo[]) => setSelected(new Set(prs.map(prKey)));
  const isSelected = (pr: SearchPRInfo) => selected.has(prKey(pr));

  return { selectedCount: selected.size, isSelected, onToggle, selectOnly };
}

function useBulkActions(
  visible: readonly SearchPRInfo[],
  selection: ReturnType<typeof useSelection>,
  reload: () => void,
) {
  const [bulkLoading, setBulkLoading] = useState(false);

  const onBulkAction = async (action: BulkPRAction, among: readonly SearchPRInfo[] = visible) => {
    const targets: BulkPRTarget[] = among
      .filter(selection.isSelected)
      .map(pr => ({ number: pr.number, repo: pr.repoFullName }));

    if (targets.length === 0) return;

    setBulkLoading(true);
    try {
      const result = await api.bulkPRAction(action, targets);
      const succeeded = result.results.filter(r => r.ok).length;
      const failed = result.results.length - succeeded;

      if (failed > 0) {
        toast.warning(`${succeeded} succeeded, ${failed} failed`);
      } else {
        toast.success(bulkSummary(action, succeeded));
      }

      selection.selectOnly([]);
      reload();
    } catch (err) {
      toast.error(errorMessage(err, 'Bulk action failed'));
    } finally {
      setBulkLoading(false);
    }
  };

  return { bulkLoading, onBulkAction };
}

/** The data and actions of the Pull Requests destination, filtered by `searchQuery`. */
export function usePullRequests(searchQuery: string): PullRequestListProps {
  const { prs, loading, error, fetchPRs } = useAssignedPRs();
  const settings = useDisplaySettings();
  const filters = useFilters(prs, searchQuery);
  const selection = useSelection();
  const bulk = useBulkActions(filters.filtered, selection, () => { void fetchPRs(); });
  const isMine = useIsMine(prs);

  const onToggleDependabotOnly = () => {
    const next = !filters.dependabotOnly;
    filters.setDependabotOnly(next);
    selection.selectOnly(next ? prs.filter(pr => isDependabotPR(pr) && pr.checkStatus === 'pass') : []);
  };

  return {
    ...settings,
    ...bulk,
    prs: filters.filtered,
    totalCount: prs.length,
    loading,
    error,
    isMine,
    hideFailing: filters.hideFailing,
    onToggleHideFailing: filters.onToggleHideFailing,
    hasDependabot: prs.some(isDependabotPR),
    dependabotOnly: filters.dependabotOnly,
    onToggleDependabotOnly,
    isSelected: selection.isSelected,
    selectedCount: selection.selectedCount,
    onToggle: selection.onToggle,
    onRefresh: () => { void fetchPRs(true); },
    onRetry: () => { void fetchPRs(); },
  };
}
