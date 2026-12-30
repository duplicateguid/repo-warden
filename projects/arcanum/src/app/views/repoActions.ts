import { openedWindow } from '../lib/openedWindow';
import { toast } from 'sonner';
import { api, type SyncResult } from '../api/client';
import type { Repository } from '../components/RepoCard';
import { errorMessage } from '../lib/errorMessage';
import { syncBlockAction, syncBlockSummary } from '../lib/syncBlock';

/** Dependencies a repo action needs to mutate dashboard state. */
export interface RepoActionContext {
  repo: Repository;
  setRepositories: React.Dispatch<React.SetStateAction<Repository[]>>;
  setSyncErrors: React.Dispatch<React.SetStateAction<Map<string, string>>>;
  addLoading: (id: string) => void;
  removeLoading: (id: string) => void;
}

/** Returns the repo list with the entry whose id matches `id` replaced by `updated`. */
export function replaceRepoById(list: Repository[], id: string, updated: Repository): Repository[] {
  return list.map(r => (r.id === id ? updated : r));
}

/** Forgets the last sync error of a repo, unless `result` says that no sync ran. */
export function clearSyncError(setSyncErrors: RepoActionContext['setSyncErrors'], id: string, result: SyncResult): void {
  if (result.busy) return;
  setSyncErrors(prev => { const next = new Map(prev); next.delete(id); return next; });
}

/** Pull (fetch + fast-forward) a single repository, replacing it on success. */
export async function pullRepoAction(ctx: RepoActionContext): Promise<void> {
  const { repo, setRepositories, addLoading, removeLoading } = ctx;
  addLoading(repo.id);
  try {
    const updated = await api.pullRepo(repo.id);
    setRepositories(prev => replaceRepoById(prev, repo.id, updated));
    toast.success(`Pulled ${repo.name}`);
  } catch (err) {
    toast.error(`Failed to pull ${repo.name}: ${errorMessage(err)}`);
  } finally {
    removeLoading(repo.id);
  }
}

/** Opens a terminal for the repo, surfacing any failure as a toast. */
export async function openTerminalAction(repo: Repository): Promise<void> {
  try {
    const { terminal } = await api.openTerminal(repo.id);
    toast.success(openedWindow(terminal));
  } catch (err) {
    toast.error(`Failed to open terminal: ${errorMessage(err)}`);
  }
}

/** How long the toast of a blocked sync stays. The card keeps the state, so it need not wait to be closed. */
const BLOCKED_TOAST_MS = 15_000;

/** What a blocked sync result says in a list or toast: the reason and the files. */
export function blockedDetail(result: SyncResult): string {
  return result.blocked ? syncBlockSummary(result.blocked) : result.detail;
}

function showBlocked(name: string, result: SyncResult): void {
  toast.error(`Can't sync ${name}: ${blockedDetail(result)}`, {
    description: result.blocked && syncBlockAction(result.blocked),
    duration: BLOCKED_TOAST_MS,
  });
}

/** Records the toast + sync-error state for a completed sync result. */
function reportSyncResult(ctx: RepoActionContext, result: SyncResult): void {
  const { repo, setSyncErrors } = ctx;
  if (result.status === 'synced') {
    toast.success(`Synced ${repo.name}: ${result.detail}`);
  } else if (result.status === 'cleaned' || result.status === 'unchanged') {
    toast.success(`${repo.name}: ${result.detail}`);
  } else if (result.status === 'skipped') {
    toast.info(`${repo.name}: ${result.detail}`);
  } else if (result.status === 'blocked') {
    showBlocked(repo.name, result); // The card shows repo.syncBlocked, not a sync error.
  } else {
    setSyncErrors(prev => new Map(prev).set(repo.id, result.detail));
    toast.error(`${repo.name}: ${result.detail}`, { duration: Infinity });
  }
}

/**
 * Sync (fetch, rebase & push) a single repo and reflect the outcome in state.
 * The user asked for this repo by name, so a conflict that an agent failed at
 * before is handed to one again. "Sync all" does not ask for that.
 */
export async function syncRepoAction(ctx: RepoActionContext): Promise<void> {
  const { repo, setRepositories, setSyncErrors, addLoading, removeLoading } = ctx;
  addLoading(repo.id);
  try {
    const { result, repo: updated } = await api.syncRepo(repo.id, { retryRebase: true });
    if (updated) setRepositories(prev => replaceRepoById(prev, repo.id, updated));
    clearSyncError(setSyncErrors, repo.id, result);
    reportSyncResult(ctx, result);
  } catch (err) {
    const msg = errorMessage(err);
    setSyncErrors(prev => new Map(prev).set(repo.id, msg));
    toast.error(`Failed to sync ${repo.name}: ${msg}`, { duration: Infinity });
  } finally {
    removeLoading(repo.id);
  }
}

/** Rewrite a repo's remote to SSH, replacing it on success. */
export async function switchToSSHAction(ctx: RepoActionContext): Promise<void> {
  const { repo, setRepositories, addLoading, removeLoading } = ctx;
  addLoading(repo.id);
  try {
    const updated = await api.switchToSSH(repo.id);
    setRepositories(prev => replaceRepoById(prev, repo.id, updated));
    toast.success(`Switched ${repo.name} to SSH`);
  } catch (err) {
    toast.error(`Failed to switch ${repo.name} to SSH: ${errorMessage(err)}`);
  } finally {
    removeLoading(repo.id);
  }
}
