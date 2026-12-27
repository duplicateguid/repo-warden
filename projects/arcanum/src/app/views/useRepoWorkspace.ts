import { trackFeature } from '../lib/usageTracking';
import { openedWindow } from '../lib/openedWindow';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { toast } from 'sonner';
import {
  api,
  type RefreshStatus,
  type PRDisplayFields,
  type PRInfo,
  type Cantrip,
  type InstalledPlugin,
  type RepoEntry,
} from '../api/client';
import type { Repository, RepoStatus } from '../components/RepoCard';
import { DEFAULT_LAYERS, type AnimationLayers } from '../components/BackgroundAnimation';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { useVisibleInterval } from '../hooks/useVisibleInterval';
import { showSyncFailures, type SyncFailure } from './repoSyncToast';

export type SortMode =
  | 'attention'
  | 'name'
  | 'name-desc'
  | 'status'
  | 'uncommitted'
  | 'behind'
  | 'manual';

export type StatusFilter = RepoStatus | 'all' | 'needs-attention' | 'pending-prs';

export type FilterKey =
  | 'all'
  | 'needs-attention'
  | 'pending-prs'
  | 'clean'
  | 'uncommitted';

const REFRESH_STATUS_POLL_MS = 30_000;
/** How often to check whether the tracked repo set changed outside the UI. */
const TRACKED_REPOS_POLL_MS = 30_000;

/** Order-insensitive identity of the tracked repo set. */
export function trackedReposKey(repos: ReadonlyArray<{ path: string }> | undefined): string {
  return (repos ?? []).map((r) => r.path).sort((a, b) => a.localeCompare(b)).join('\n');
}

const STATUS_SCORE: Record<string, number> = {
  conflict: 100,
  diverged: 80,
  uncommitted: 60,
  behind: 40,
  ahead: 20,
  missing: 10,
  clean: 0,
};

export function attentionScore(repo: Repository, syncErrors?: Map<string, string>): number {
  const hasSyncError = syncErrors?.has(repo.id) ? 90 : 0;
  return hasSyncError + (STATUS_SCORE[repo.status] ?? 0) + repo.uncommittedChanges * 0.1 + repo.behind * 0.01;
}

/** Dependencies a repo action needs to mutate dashboard state. */
interface RepoActionContext {
  repo: Repository;
  setRepositories: React.Dispatch<React.SetStateAction<Repository[]>>;
  setSyncErrors: React.Dispatch<React.SetStateAction<Map<string, string>>>;
  addLoading: (id: string) => void;
  removeLoading: (id: string) => void;
}

/** Human-readable message for an unknown thrown value. */
export function actionErrorMessage(err: unknown): string {
  return err instanceof Error ? err.message : 'Unknown error';
}

function withMembership(set: Set<string>, id: string, member: boolean): Set<string> {
  const next = new Set(set);
  if (member) next.add(id);
  else next.delete(id);
  return next;
}

interface FreezeToggle { repoId: string; member: boolean }

function removePending(pending: FreezeToggle[], toggle: FreezeToggle): void {
  const idx = pending.indexOf(toggle);
  if (idx >= 0) pending.splice(idx, 1);
}

/** Confirmed server set with the still-pending toggles re-applied in order. */
function reconcileFrozen(confirmed: Set<string>, pending: FreezeToggle[]): Set<string> {
  return pending.reduce((acc, t) => withMembership(acc, t.repoId, t.member), new Set(confirmed));
}

/** Returns the repo list with the entry whose id matches `id` replaced by `updated`. */
function replaceRepoById(list: Repository[], id: string, updated: Repository): Repository[] {
  return list.map(r => (r.id === id ? updated : r));
}

/** Pull (fetch + fast-forward) a single repository, replacing it on success. */
async function pullRepoAction(ctx: RepoActionContext): Promise<void> {
  const { repo, setRepositories, addLoading, removeLoading } = ctx;
  addLoading(repo.id);
  try {
    const updated = await api.pullRepo(repo.id);
    setRepositories(prev => replaceRepoById(prev, repo.id, updated));
    toast.success(`Pulled ${repo.name}`);
  } catch (err) {
    toast.error(`Failed to pull ${repo.name}: ${actionErrorMessage(err)}`);
  } finally {
    removeLoading(repo.id);
  }
}

/** Opens a terminal for the repo, surfacing any failure as a toast. */
async function openTerminalAction(repo: Repository): Promise<void> {
  try {
    const { terminal } = await api.openTerminal(repo.id);
    toast.success(openedWindow(terminal));
  } catch (err) {
    toast.error(`Failed to open terminal: ${actionErrorMessage(err)}`);
  }
}

/** Records the toast + sync-error state for a completed sync result. */
function reportSyncResult(ctx: RepoActionContext, result: { status: string; detail: string }): void {
  const { repo, setSyncErrors } = ctx;
  if (result.status === 'synced') {
    toast.success(`Synced ${repo.name}: ${result.detail}`);
  } else if (result.status === 'cleaned') {
    toast.success(`${repo.name}: ${result.detail}`);
  } else if (result.status === 'skipped') {
    toast.info(`${repo.name}: ${result.detail}`);
  } else {
    setSyncErrors(prev => new Map(prev).set(repo.id, result.detail));
    toast.error(`${repo.name}: ${result.detail}`, { duration: Infinity });
  }
}

/** Sync (fetch, rebase & push) a single repo and reflect the outcome in state. */
async function syncRepoAction(ctx: RepoActionContext): Promise<void> {
  const { repo, setRepositories, setSyncErrors, addLoading, removeLoading } = ctx;
  addLoading(repo.id);
  try {
    const { result, repo: updated } = await api.syncRepo(repo.id);
    if (updated) setRepositories(prev => replaceRepoById(prev, repo.id, updated));
    setSyncErrors(prev => { const next = new Map(prev); next.delete(repo.id); return next; });
    reportSyncResult(ctx, result);
    const succeeded = result.status === 'synced' || result.status === 'cleaned';
    api.postSync(succeeded ? [repo.id] : []).catch(() => {});
  } catch (err) {
    const msg = actionErrorMessage(err);
    setSyncErrors(prev => new Map(prev).set(repo.id, msg));
    toast.error(`Failed to sync ${repo.name}: ${msg}`, { duration: Infinity });
  } finally {
    removeLoading(repo.id);
  }
}

/** Rewrite a repo's remote to SSH, replacing it on success. */
async function switchToSSHAction(ctx: RepoActionContext): Promise<void> {
  const { repo, setRepositories, addLoading, removeLoading } = ctx;
  addLoading(repo.id);
  try {
    const updated = await api.switchToSSH(repo.id);
    setRepositories(prev => replaceRepoById(prev, repo.id, updated));
    toast.success(`Switched ${repo.name} to SSH`);
  } catch (err) {
    toast.error(`Failed to switch ${repo.name} to SSH: ${actionErrorMessage(err)}`);
  } finally {
    removeLoading(repo.id);
  }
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
  const [pinnedIds, setPinnedIds] = useState<Set<string>>(new Set());
  const [frozenIds, setFrozenIds] = useState<Set<string>>(new Set());
  const frozenRef = useRef<Set<string>>(frozenIds);
  const confirmedFrozenRef = useRef<Set<string>>(new Set());
  const pendingFreezeRef = useRef<FreezeToggle[]>([]);
  const freezeQueueRef = useRef<Promise<void>>(Promise.resolve());
  const applyFrozen = useCallback((next: Set<string>) => {
    frozenRef.current = next;
    setFrozenIds(next);
  }, []);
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

  // Mirror loadingRepos into a ref so event-driven refreshes can read the
  // latest in-flight set without re-subscribing.
  const loadingReposRef = useRef(loadingRepos);
  useEffect(() => { loadingReposRef.current = loadingRepos; }, [loadingRepos]);

  // The tracked repo set as of the last fetch, used to notice repos added or
  // removed outside the UI (`arc scan` in a terminal) without re-running the
  // expensive per-repo git status on every poll.
  const trackedReposKeyRef = useRef<string | null>(null);

  const fetchRepos = useCallback(async () => {
    try {
      const [repos, cfg, mergedCantrips] = await Promise.all([api.listRepos(), api.getConfig(), api.getCantrips()]);
      trackedReposKeyRef.current = trackedReposKey(cfg.repos);
      // Preserve the local (optimistic) copy of any repo that has an action
      // in flight so a background refresh doesn't clobber pending UI state.
      setRepositories(prev => {
        const inFlight = loadingReposRef.current;
        if (inFlight.size === 0) return repos;
        const prevById = new Map(prev.map(r => [r.id, r]));
        return repos.map(r => (inFlight.has(r.id) && prevById.has(r.id) ? prevById.get(r.id)! : r));
      });
      if (cfg.pinned_repos?.length) {
        setPinnedIds(new Set(cfg.pinned_repos));
      }
      if (cfg.auto_sync_excluded_repos) {
        confirmedFrozenRef.current = new Set(cfg.auto_sync_excluded_repos);
        applyFrozen(reconcileFrozen(confirmedFrozenRef.current, pendingFreezeRef.current));
      }
      if (cfg.pr_display) {
        setPrDisplayFields(cfg.pr_display);
      }
      setCantrips(mergedCantrips);
    } catch (err) {
      toast.error(`Failed to load repositories: ${err instanceof Error ? err.message : 'Unknown error'}`);
    } finally {
      setLoading(false);
    }
  }, [applyFrozen]);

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

  const togglePin = useCallback(async (repoId: string) => {
    setPinnedIds(prev => {
      const next = new Set(prev);
      if (next.has(repoId)) {
        next.delete(repoId);
      } else {
        next.add(repoId);
      }
      // Fire-and-forget persist to config.
      api.updateConfig({ pinned_repos: Array.from(next) }).catch(() => {});
      return next;
    });
  }, []);

  // Saves are serialized so the daemon applies whole-list writes in order. Each save sends the
  // latest intended set at send time; on failure the UI falls back to the last confirmed server
  // set plus toggles that are still pending, so it never disagrees with the server once drained.
  const toggleFreeze = useCallback(async (repoId: string) => {
    const wasFrozen = frozenRef.current.has(repoId);
    const toggle: FreezeToggle = { repoId, member: !wasFrozen };
    pendingFreezeRef.current.push(toggle);
    applyFrozen(withMembership(frozenRef.current, repoId, toggle.member));
    const run = async () => {
      const payload = new Set(frozenRef.current);
      try {
        await api.updateConfig({ auto_sync_excluded_repos: Array.from(payload) });
        confirmedFrozenRef.current = payload;
        removePending(pendingFreezeRef.current, toggle);
      } catch (err) {
        removePending(pendingFreezeRef.current, toggle);
        applyFrozen(reconcileFrozen(confirmedFrozenRef.current, pendingFreezeRef.current));
        toast.error(`Failed to ${wasFrozen ? 'unfreeze' : 'freeze'} repo: ${actionErrorMessage(err)}`);
      }
    };
    const next = freezeQueueRef.current.then(run);
    freezeQueueRef.current = next;
    await next;
  }, [applyFrozen]);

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
    ['refresh.complete', 'refresh.ecosystem.complete', 'security.scan.complete'],
    () => { void fetchRepos(); },
    { debounceMs: 800, visibilityGated: true },
  );

  const needsAttention = useCallback((repo: Repository) => {
    return repo.status === 'conflict' || repo.status === 'diverged' ||
           (repo.status as string) === 'missing' || syncErrors.has(repo.id);
  }, [syncErrors]);

  const sortedAndFilteredRepos = useMemo(() => {
    const filtered = repositories.filter(repo => {
      const matchesSearch = repo.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
                           repo.path.toLowerCase().includes(searchQuery.toLowerCase()) ||
                           repo.branch.toLowerCase().includes(searchQuery.toLowerCase());
      let matchesStatus: boolean;
      if (statusFilter === 'all') {
        matchesStatus = true;
      } else if (statusFilter === 'needs-attention') {
        matchesStatus = needsAttention(repo);
      } else if (statusFilter === 'pending-prs') {
        matchesStatus = reposWithPR.has(repo.id);
      } else {
        matchesStatus = repo.status === statusFilter;
      }
      return matchesSearch && matchesStatus;
    });

    if (sortMode === 'manual') {
      const pinned = filtered.filter(r => pinnedIds.has(r.id));
      const unpinned = filtered.filter(r => !pinnedIds.has(r.id));
      return [...pinned, ...unpinned];
    }

    const sorted = [...filtered].sort((a, b) => {
      switch (sortMode) {
        case 'attention':
          return attentionScore(b, syncErrors) - attentionScore(a, syncErrors) || a.name.localeCompare(b.name);
        case 'name':
          return a.name.localeCompare(b.name);
        case 'name-desc':
          return b.name.localeCompare(a.name);
        case 'status':
          return (STATUS_SCORE[b.status] ?? 0) - (STATUS_SCORE[a.status] ?? 0) || a.name.localeCompare(b.name);
        case 'uncommitted':
          return b.uncommittedChanges - a.uncommittedChanges || a.name.localeCompare(b.name);
        case 'behind':
          return b.behind - a.behind || a.name.localeCompare(b.name);
        default:
          return 0;
      }
    });

    const pinned = sorted.filter(r => pinnedIds.has(r.id));
    const unpinned = sorted.filter(r => !pinnedIds.has(r.id));
    return [...pinned, ...unpinned];
  }, [repositories, searchQuery, statusFilter, sortMode, pinnedIds, syncErrors, needsAttention, reposWithPR]);

  const pinnedRepos = useMemo(
    () => sortedAndFilteredRepos.filter(r => pinnedIds.has(r.id)),
    [sortedAndFilteredRepos, pinnedIds],
  );
  const unpinnedRepos = useMemo(
    () => sortedAndFilteredRepos.filter(r => !pinnedIds.has(r.id)),
    [sortedAndFilteredRepos, pinnedIds],
  );

  const openDetailFromNotification = useCallback((repoId: string, tab?: string) => {
    const query = tab ? `?tab=${tab}` : '';
    navigate(`/repo/${repoId}${query}`);
  }, [navigate]);

  const handleRepoAction = useCallback(async (repoId: string, action: string) => {
    const repo = repositories.find(r => r.id === repoId);
    if (!repo) return;

    const ctx: RepoActionContext = { repo, setRepositories, setSyncErrors, addLoading, removeLoading };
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
  }, [repositories, setRepositories, setSyncErrors, addLoading, removeLoading, togglePin, toggleFreeze, navigate, setAmendRepo, setAmendDialogOpen]);

  const handleRunInTerminal = useCallback((repoId: string, command: string) => {
    const repo = repositories.find(r => r.id === repoId);
    if (!repo) return;
    navigate(`/repo/${repo.id}?tab=terminal`, { state: { command, key: Date.now() } });
  }, [repositories, navigate]);

  const handleRunFleetCantrip = (command: string) => {
    setFleetCommand(command);
    setFleetPaneOpen(true);
  };

  const syncAll = useCallback(async () => {
    const repoIds = repositories.filter(r => !frozenIds.has(r.id)).map(r => r.id);
    setLoadingRepos(new Set(repoIds));

    const total = repositories.length;
    let done = 0;
    const failures: SyncFailure[] = [];
    const counts = { synced: 0, cleaned: 0, skipped: 0, failed: 0 };
    const updatedRepoIds: string[] = [];

    const progressId = toast.loading(`Syncing 0/${total} complete…`);

    const syncOne = async (repo: Repository) => {
      if (frozenIds.has(repo.id)) {
        counts.skipped++;
        done++;
        toast.loading(`Syncing ${done}/${total} complete…`, { id: progressId });
        return;
      }
      try {
        const { result, repo: updated } = await api.syncRepo(repo.id);
        if (updated) setRepositories(prev => replaceRepoById(prev, repo.id, updated));
        setSyncErrors(prev => { const next = new Map(prev); next.delete(repo.id); return next; });

        if (result.status === 'synced') counts.synced++;
        else if (result.status === 'cleaned') counts.cleaned++;
        else if (result.status === 'skipped') counts.skipped++;
        else {
          counts.failed++;
          setSyncErrors(prev => new Map(prev).set(repo.id, result.detail));
          failures.push({ name: repo.name, detail: result.detail });
        }
        if (result.status === 'synced' || result.status === 'cleaned') {
          updatedRepoIds.push(repo.id);
        }
      } catch (err) {
        counts.failed++;
        const msg = err instanceof Error ? err.message : 'Unknown error';
        setSyncErrors(prev => new Map(prev).set(repo.id, msg));
        failures.push({ name: repo.name, detail: msg });
      } finally {
        removeLoading(repo.id);
        done++;
        toast.loading(`Syncing ${done}/${total} complete…`, { id: progressId });
      }
    };

    await Promise.allSettled(repositories.map(syncOne));

    api.postSync(updatedRepoIds).catch(() => {});

    const parts: string[] = [];
    if (counts.synced > 0) parts.push(`${counts.synced} synced`);
    if (counts.cleaned > 0) parts.push(`${counts.cleaned} cleaned`);
    if (counts.skipped > 0) parts.push(`${counts.skipped} skipped`);
    if (counts.failed > 0) parts.push(`${counts.failed} failed`);
    const summary = parts.join(', ');

    if (failures.length > 0) {
      toast.warning(`Sync complete: ${summary}`, { id: progressId });
      showSyncFailures(failures);
    } else {
      toast.success(`Sync complete: ${summary}`, { id: progressId });
    }

    api.getRefreshStatus().then(setRefreshStatus).catch(() => {});
  }, [repositories, frozenIds, removeLoading]);

  const scanRepos = useCallback(async () => {
    addLoading('scan');
    try {
      const result = await api.scan();
      toast.success(`Found ${result.found} repos (${result.added} new, ${result.removed} removed)`);
      if (result.missing?.length) {
        toast.warning(`Skipped scan ${result.missing.length === 1 ? 'root that no longer exists' : 'roots that no longer exist'}: ${result.missing.join(', ')}`);
      }
      await fetchRepos();
    } catch (err) {
      toast.error(`Scan failed: ${err instanceof Error ? err.message : 'Unknown error'}`);
    } finally {
      removeLoading('scan');
    }
  }, [addLoading, removeLoading, fetchRepos]);

  const handleGlobalAction = useCallback(async (action: string) => {
    if (action === 'syncAll') {
      await syncAll();
    } else if (action === 'scan') {
      await scanRepos();
    }
  }, [syncAll, scanRepos]);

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
    void persistRepoOrder(repositories.map(r => r.path));
  }, [sortMode, repositories, persistRepoOrder]);

  const filterOrder: FilterKey[] = ['all', 'needs-attention', 'pending-prs', 'clean', 'uncommitted'];

  const filterLabels: Record<FilterKey, string> = {
    'all': 'All',
    'needs-attention': 'Needs Attention',
    'pending-prs': 'Pending PRs',
    'clean': 'Clean',
    'uncommitted': 'Uncommitted',
  };

  const statusCounts = useMemo(() => {
    const counts: Record<FilterKey, number> = {
      'all': repositories.length,
      'needs-attention': 0,
      'pending-prs': reposWithPR.size,
      'clean': 0,
      'uncommitted': 0,
    };
    repositories.forEach(repo => {
      const status = repo.status as string;
      if (status in counts) (counts as Record<string, number>)[status]++;
      if (needsAttention(repo)) counts['needs-attention']++;
    });
    return counts;
  }, [repositories, reposWithPR, needsAttention]);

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
    setRepositories,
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
