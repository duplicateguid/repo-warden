import { trackFeature } from '../lib/usageTracking';
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { toast } from 'sonner';
import { api, type RefreshStatus, type PRDisplayFields, type PRInfo, type Cantrip, type InstalledPlugin, type RepoEntry } from '../api/client';
import type { Repository } from '../components/RepoCard';
import { DEFAULT_LAYERS, type AnimationLayers } from '../components/BackgroundAnimation';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { useVisibleInterval } from '../hooks/useVisibleInterval';
import {
  NOTIFICATION_REBASE_HANDED_OVER,
  NOTIFICATION_REBASE_RESOLVED,
  NOTIFICATION_REBASE_ROLLED_BACK,
} from '../lib/notification-types';
import type { SortMode, StatusFilter, FilterKey } from './repoSorting';
import { useRepoListView } from './useRepoListView';
import { useRepoGlobalActions } from './useRepoGlobalActions';
import { useSavedRepoSet } from './useSavedRepoSet';
import { type RepoActionContext, pullRepoAction, openTerminalAction, syncRepoAction, switchToSSHAction } from './repoActions';
import { errorMessage } from '../lib/errorMessage';

export { type SortMode, type StatusFilter, type FilterKey, attentionScore } from './repoSorting';

const REFRESH_STATUS_POLL_MS = 30_000;
/** How often to check whether the tracked repo set changed outside the UI. */
const TRACKED_REPOS_POLL_MS = 30_000;

/** Order-insensitive identity of the tracked repo set. */
export function trackedReposKey(repos: ReadonlyArray<{ path: string }> | undefined): string {
  return (repos ?? []).map((r) => r.path).sort((a, b) => a.localeCompare(b)).join('\n');
}

/** Records `at` for each repository that `next` holds a new entry for. */
function markReplaced(prev: Repository[], next: Repository[], at: number, marks: Map<string, number>): void {
  const before = new Set(prev);
  for (const repo of next) {
    if (!before.has(repo)) marks.set(repo.id, at);
  }
}

/** The loaded list, with the local entry kept for each repository that `isStale` says the load is too old for. */
export function keepLocalRepos(prev: Repository[], loaded: Repository[], isStale: (id: string) => boolean): Repository[] {
  const prevById = new Map(prev.map(r => [r.id, r]));
  return loaded.map(r => (isStale(r.id) ? prevById.get(r.id) ?? r : r));
}

/**
 * Owns all Repositories dashboard state and handlers. Extracted verbatim from
 * the former monolithic App component so the dashboard can live behind the
 * Repositories route while the shell hosts cross-cutting overlays. The shell's
 * topbar search query is passed in so filtering stays driven by the shared
 * search box.
 */
export function useRepoWorkspace(searchQuery: string) {
  const [repositories, setRepositories] = useState<Repository[]>([]);
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [showFilters, setShowFilters] = useState(false);
  const [loading, setLoading] = useState(true);
  const [loadingRepos, setLoadingRepos] = useState<Set<string>>(new Set());
  const [sortMode, setSortMode] = useState<SortMode>(() =>
    (localStorage.getItem('arcanum-sort') as SortMode) || 'attention',
  );
  const { ids: pinnedIds, beginLoad: beginPinnedLoad, toggle: togglePin } =
    useSavedRepoSet('pinned_repos', 'pin', 'unpin');
  const { ids: frozenIds, beginLoad: beginFrozenLoad, toggle: toggleFreeze } =
    useSavedRepoSet('auto_sync_excluded_repos', 'freeze', 'unfreeze');
  const [showSortMenu, setShowSortMenu] = useState(false);
  const [refreshStatus, setRefreshStatus] = useState<RefreshStatus | null>(null);
  const [fleetPaneOpen, setFleetPaneOpen] = useState(false);
  const [fleetCommand, setFleetCommand] = useState<string | undefined>(undefined);
  const [animationEnabled, setAnimationEnabled] = useState(() =>
    localStorage.getItem('arcanum-animation') !== 'false',
  );
  const [animationLayers, setAnimationLayers] = useState<AnimationLayers>(() => {
    try {
      const saved = localStorage.getItem('arcanum-animation-layers');
      if (saved) return { ...DEFAULT_LAYERS, ...JSON.parse(saved) };
    } catch { /* ignore */ }
    return DEFAULT_LAYERS;
  });
  const [amendDialogOpen, setAmendDialogOpen] = useState(false);
  const [amendRepo, setAmendRepo] = useState<Repository | null>(null);
  const [syncErrors, setSyncErrors] = useState<Map<string, string>>(new Map());
  const [prDisplayFields, setPrDisplayFields] = useState<PRDisplayFields | undefined>(undefined);
  const [reposWithPR, setReposWithPR] = useState<Set<string>>(new Set());
  const [cantrips, setCantrips] = useState<Record<string, Cantrip>>({});
  const [installedPlugins, setInstalledPlugins] = useState<InstalledPlugin[]>([]);
  // Until the aspects have been listed, one that is missing is not known to be off.
  const [aspectsListed, setAspectsListed] = useState(false);
  const navigate = useNavigate();

  const handlePRLoaded = useCallback((repoId: string, pr: PRInfo | null) => {
    setReposWithPR(prev => {
      if (pr) {
        if (prev.has(repoId)) return prev;
        const next = new Set(prev);
        next.add(repoId);
        return next;
      }
      if (!prev.has(repoId)) return prev;
      const next = new Set(prev);
      next.delete(repoId);
      return next;
    });
  }, []);

  const handleAnimationToggle = useCallback((enabled: boolean) => {
    setAnimationEnabled(enabled);
    localStorage.setItem('arcanum-animation', String(enabled));
  }, []);

  const handleLayersChange = useCallback((layers: AnimationLayers) => {
    setAnimationLayers(layers);
    localStorage.setItem('arcanum-animation-layers', JSON.stringify(layers));
  }, []);

  // The cards' callbacks read the list from here. If they depended on it, a change
  // to one repository would re-render every card. A layout effect, so that a drop
  // right after a drag moved a card sees the new order.
  const repositoriesRef = useRef(repositories);
  useLayoutEffect(() => { repositoriesRef.current = repositories; }, [repositories]);

  // Mirror loadingRepos into a ref so event-driven refreshes can read the
  // latest in-flight set without re-subscribing.
  const loadingReposRef = useRef(loadingRepos);
  useEffect(() => { loadingReposRef.current = loadingRepos; }, [loadingRepos]);

  // The tracked repo set as of the last fetch, used to notice repos added or
  // removed outside the UI (`arc scan` in a terminal) without re-running the
  // expensive per-repo git status on every poll.
  const trackedReposKeyRef = useRef<string | null>(null);
  // Only the newest load may publish, so a slow one cannot undo a later one.
  const latestLoad = useRef(0);
  // For each repository that an action replaced, the number of the newest load
  // then started. That load and those before it may hold the older state.
  const replacedAt = useRef(new Map<string, number>());

  /** `setRepositories` for actions: remembers which repositories they replaced. */
  const applyRepoChange = useCallback((change: React.SetStateAction<Repository[]>) => {
    // Read now: React may run the updater after a later load has started.
    const at = latestLoad.current;
    setRepositories(prev => {
      const next = typeof change === 'function' ? change(prev) : change;
      markReplaced(prev, next, at, replacedAt.current);
      return next;
    });
  }, []);

  const fetchRepos = useCallback(async () => {
    const request = ++latestLoad.current;
    const loadPinned = beginPinnedLoad();
    const loadFrozen = beginFrozenLoad();
    try {
      const [repos, cfg, mergedCantrips] = await Promise.all([api.listRepos(), api.getConfig(), api.getCantrips()]);
      if (request !== latestLoad.current) return;
      trackedReposKeyRef.current = trackedReposKey(cfg.repos);
      // Preserve the local copy of any repo that has an action in flight, or
      // whose action answered after this load began, so a background refresh
      // doesn't clobber pending or newer state.
      setRepositories(prev => keepLocalRepos(prev, repos, id =>
        loadingReposRef.current.has(id) || (replacedAt.current.get(id) ?? 0) >= request,
      ));
      // The server sends null for a list that the config file does not have.
      loadPinned(cfg.pinned_repos ?? []);
      loadFrozen(cfg.auto_sync_excluded_repos ?? []);
      if (cfg.pr_display) {
        setPrDisplayFields(cfg.pr_display);
      }
      setCantrips(mergedCantrips);
    } catch (err) {
      if (request !== latestLoad.current) return;
      toast.error(`Failed to load repositories: ${errorMessage(err)}`);
    }
    setLoading(false);
  }, [beginPinnedLoad, beginFrozenLoad]);

  useEffect(() => {
    fetchRepos();
  }, [fetchRepos]);

  const checkTrackedRepos = useCallback(() => {
    api.getConfig()
      .then((cfg) => {
        const known = trackedReposKeyRef.current;
        if (known !== null && trackedReposKey(cfg.repos) !== known) void fetchRepos();
      })
      .catch(() => {});
  }, [fetchRepos]);
  useVisibleInterval(checkTrackedRepos, TRACKED_REPOS_POLL_MS);

  const fetchPlugins = useCallback(async () => {
    try {
      const [runeRes, aspectRes] = await Promise.all([
        api.listRunes().catch(() => ({ runes: [] })),
        api.listAspects().catch(() => null),
      ]);
      const plugins: InstalledPlugin[] = [];
      for (const r of runeRes.runes) {
        if (r.enabled) plugins.push({ name: r.name, type: 'rune', shortDescription: r.shortDescription });
      }
      for (const a of aspectRes?.aspects ?? []) {
        if (a.enabled) plugins.push({ name: a.name, type: 'aspect', shortDescription: a.shortDescription });
      }
      setInstalledPlugins(plugins);
      if (aspectRes) setAspectsListed(true);
    } catch { /* best-effort */ }
  }, []);

  useEffect(() => {
    fetchPlugins();
  }, [fetchPlugins]);

  // Persist sort preference.
  useEffect(() => {
    localStorage.setItem('arcanum-sort', sortMode);
  }, [sortMode]);

  // Poll refresh status periodically, but not while the tab is hidden.
  const fetchRefreshStatus = useCallback(() => {
    api.getRefreshStatus().then(setRefreshStatus).catch(() => {});
  }, []);
  useEffect(() => {
    fetchRefreshStatus();
  }, [fetchRefreshStatus]);
  useVisibleInterval(fetchRefreshStatus, REFRESH_STATUS_POLL_MS);

  const addLoading = useCallback((id: string) => {
    setLoadingRepos(prev => new Set(prev).add(id));
  }, []);

  const removeLoading = useCallback((id: string) => {
    setLoadingRepos(prev => {
      const next = new Set(prev);
      next.delete(id);
      return next;
    });
  }, []);

  // Live-refresh the repo list when the backend reports that a background
  // git refresh, ecosystem detection, or security scan changed repo state.
  useLiveRefresh(
    [
      'refresh.complete', 'refresh.ecosystem.complete', 'security.scan.complete', 'security.scan.failed',
      // An agent took over a stopped rebase, or is done with it.
      NOTIFICATION_REBASE_HANDED_OVER, NOTIFICATION_REBASE_RESOLVED, NOTIFICATION_REBASE_ROLLED_BACK,
    ],
    () => { void fetchRepos(); },
    { debounceMs: 800, visibilityGated: true },
  );

  const { sortedAndFilteredRepos, pinnedRepos, unpinnedRepos, statusCounts } = useRepoListView({
    repositories,
    searchQuery,
    statusFilter,
    sortMode,
    pinnedIds,
    syncErrors,
    reposWithPR,
  });

  const openDetailFromNotification = useCallback((repoId: string, tab?: string) => {
    const query = tab ? `?tab=${tab}` : '';
    navigate(`/repo/${repoId}${query}`);
  }, [navigate]);

  const handleRepoAction = useCallback(async (repoId: string, action: string) => {
    const repo = repositoriesRef.current.find(r => r.id === repoId);
    if (!repo) return;

    const ctx: RepoActionContext = { repo, setRepositories: applyRepoChange, setSyncErrors, addLoading, removeLoading };
    trackFeature(`Repo action: ${action}`);

    switch (action) {
      case 'pin':
        togglePin(repoId);
        return;
      case 'freeze':
        toggleFreeze(repoId);
        return;
      case 'detail':
        navigate(`/repo/${repo.id}`);
        return;
      case 'amend':
        setAmendRepo(repo);
        setAmendDialogOpen(true);
        return;
      case 'security':
        navigate(`/repo/${repo.id}?tab=security`);
        return;
      case 'terminal':
        await openTerminalAction(repo);
        return;
      case 'pull':
        await pullRepoAction(ctx);
        return;
      case 'sync':
        await syncRepoAction(ctx);
        return;
      case 'switch-to-ssh':
        await switchToSSHAction(ctx);
        return;
      default:
        return;
    }
  }, [applyRepoChange, setSyncErrors, addLoading, removeLoading, togglePin, toggleFreeze, navigate, setAmendRepo, setAmendDialogOpen]);

  const handleRunInTerminal = useCallback((repoId: string, command: string) => {
    const repo = repositoriesRef.current.find(r => r.id === repoId);
    if (!repo) return;
    navigate(`/repo/${repo.id}?tab=terminal`, { state: { command, key: Date.now() } });
  }, [navigate]);

  const handleRunFleetCantrip = (command: string) => {
    setFleetCommand(command);
    setFleetPaneOpen(true);
  };

  const handleGlobalAction = useRepoGlobalActions({
    repositories,
    frozenIds,
    setRepositories: applyRepoChange,
    setSyncErrors,
    setLoadingRepos,
    setRefreshStatus,
    addLoading,
    removeLoading,
    fetchRepos,
  });

  const moveRepo = useCallback((dragIndex: number, hoverIndex: number) => {
    setRepositories(prevRepos => {
      const newRepos = [...prevRepos];
      const [removed] = newRepos.splice(dragIndex, 1);
      newRepos.splice(hoverIndex, 0, removed);
      return newRepos;
    });
  }, []);

  // A config RepoEntry carries ecosystem metadata that the Repository view model
  // does not. The server's RepoEntry.UnmarshalJSON accepts a bare string, so
  // sending paths persisted the order without erroring — while silently dropping
  // `ecosystems`/`ecosystemPaths` for every repo on each reorder. Re-send the
  // stored entries in the new order instead, keeping any the view can't see.
  const persistRepoOrder = useCallback(async (order: string[]) => {
    try {
      const stored = (await api.getConfig()).repos ?? [];
      const byPath = new Map(stored.map(entry => [entry.path, entry]));
      const seen = new Set(order);
      const ordered: RepoEntry[] = [
        ...order.map(path => byPath.get(path) ?? { path }),
        ...stored.filter(entry => !seen.has(entry.path)),
      ];
      await api.updateConfig({ repos: ordered });
    } catch {
      // Manual order is cosmetic; a failed persist must not break the drop.
    }
  }, []);

  const onDropRepo = useCallback(() => {
    if (sortMode !== 'manual') return;
    void persistRepoOrder(repositoriesRef.current.map(r => r.path));
  }, [sortMode, persistRepoOrder]);

  const filterOrder: FilterKey[] = ['all', 'needs-attention', 'pending-prs', 'clean', 'uncommitted'];

  const filterLabels: Record<FilterKey, string> = {
    'all': 'All',
    'needs-attention': 'Needs Attention',
    'pending-prs': 'Pending PRs',
    'clean': 'Clean',
    'uncommitted': 'Uncommitted',
  };

  // Safe auto-reload after an arc update should defer while a dialog/pane is
  // open or an action is in flight. Settings open-state lives in the shell, so
  // the shell combines it with this flag.
  const busy =
    fleetPaneOpen ||
    amendDialogOpen ||
    loadingRepos.size > 0;

  return {
    // data
    repositories,
    setRepositories: applyRepoChange,
    loading,
    loadingRepos,
    refreshStatus,
    cantrips,
    installedPlugins,
    aspectsListed,
    prDisplayFields,
    syncErrors,
    // sorting / filtering
    sortMode,
    setSortMode,
    showSortMenu,
    setShowSortMenu,
    statusFilter,
    setStatusFilter,
    showFilters,
    setShowFilters,
    filterOrder,
    filterLabels,
    statusCounts,
    sortedAndFilteredRepos,
    pinnedRepos,
    unpinnedRepos,
    pinnedIds,
    frozenIds,
    // handlers
    handleRepoAction,
    handleRunInTerminal,
    handleRunFleetCantrip,
    handleGlobalAction,
    handlePRLoaded,
    moveRepo,
    onDropRepo,
    fetchRepos,
    fetchPlugins,
    // detail navigation
    openDetailFromNotification,
    // amend dialog
    amendDialogOpen,
    setAmendDialogOpen,
    amendRepo,
    // fleet pane
    fleetPaneOpen,
    setFleetPaneOpen,
    fleetCommand,
    setFleetCommand,
    // animation / background
    animationEnabled,
    animationLayers,
    handleAnimationToggle,
    handleLayersChange,
    // misc
    busy,
  };
}

export type RepoWorkspace = ReturnType<typeof useRepoWorkspace>;
