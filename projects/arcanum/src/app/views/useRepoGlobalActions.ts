import { useCallback } from 'react';
import { toast } from 'sonner';
import { api, type RefreshStatus } from '../api/client';
import type { Repository } from '../components/RepoCard';
import { type RepoActionContext, blockedDetail, clearSyncError, replaceRepoById } from './repoActions';
import { showSyncBlocked, showSyncFailures, type SyncFailure } from './repoSyncToast';
import { errorMessage } from '../lib/errorMessage';
import { forEachLimited } from '../lib/forEachLimited';

/**
 * How many repositories "sync all" syncs at once. Half of the server's own limit
 * for a bulk sync, so that other requests are still answered meanwhile.
 */
export const SYNC_ALL_LIMIT = 8;

/** What a sync can come to, in the order of the summary. */
const OUTCOMES = ['synced', 'cleaned', 'unchanged', 'skipped', 'blocked', 'failed'] as const;
type Outcome = (typeof OUTCOMES)[number];

/** The outcome of a sync's status; one that is not known counts as a failure. */
function outcomeOf(status: string): Outcome {
  return OUTCOMES.find(outcome => outcome === status) ?? 'failed';
}

interface GlobalActionInputs extends Omit<RepoActionContext, 'repo'> {
  repositories: Repository[];
  frozenIds: Set<string>;
  setLoadingRepos: React.Dispatch<React.SetStateAction<Set<string>>>;
  setRefreshStatus: (status: RefreshStatus) => void;
  fetchRepos: () => Promise<void>;
}

/** The dashboard-wide actions, "sync all" and "scan"; returns their dispatcher. */
export function useRepoGlobalActions({
  repositories,
  frozenIds,
  setRepositories,
  setSyncErrors,
  setLoadingRepos,
  setRefreshStatus,
  addLoading,
  removeLoading,
  fetchRepos,
}: GlobalActionInputs) {
  const syncAll = useCallback(async () => {
    const repoIds = repositories.filter(r => !frozenIds.has(r.id)).map(r => r.id);
    setLoadingRepos(new Set(repoIds));

    const total = repositories.length;
    let done = 0;
    const failures: SyncFailure[] = [];
    const blocked: SyncFailure[] = [];
    const counts: Record<Outcome, number> = { synced: 0, cleaned: 0, unchanged: 0, skipped: 0, blocked: 0, failed: 0 };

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
        clearSyncError(setSyncErrors, repo.id, result);

        const outcome = outcomeOf(result.status);
        counts[outcome]++;
        if (outcome === 'blocked') {
          blocked.push({ name: repo.name, detail: blockedDetail(result) });
        } else if (outcome === 'failed') {
          setSyncErrors(prev => new Map(prev).set(repo.id, result.detail));
          failures.push({ name: repo.name, detail: result.detail });
        }
      } catch (err) {
        counts.failed++;
        const msg = errorMessage(err);
        setSyncErrors(prev => new Map(prev).set(repo.id, msg));
        failures.push({ name: repo.name, detail: msg });
      } finally {
        removeLoading(repo.id);
        done++;
        toast.loading(`Syncing ${done}/${total} complete…`, { id: progressId });
      }
    };

    await forEachLimited(repositories, SYNC_ALL_LIMIT, syncOne);

    const summary = OUTCOMES.filter(outcome => counts[outcome] > 0).map(outcome => `${counts[outcome]} ${outcome}`).join(', ');
    const notify = failures.length + blocked.length > 0 ? toast.warning : toast.success;
    notify(`Sync complete: ${summary}`, { id: progressId });
    if (blocked.length > 0) showSyncBlocked(blocked);
    if (failures.length > 0) showSyncFailures(failures);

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
      toast.error(`Scan failed: ${errorMessage(err)}`);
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

  return handleGlobalAction;
}
