import { openedWindow } from '../lib/openedWindow';
import { toast } from 'sonner';
import { api } from '../api/client';
import type { Repository } from '../components/RepoCard';

/** Dependencies a repo action needs to mutate dashboard state. */
export interface RepoActionContext {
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

/** Returns the repo list with the entry whose id matches `id` replaced by `updated`. */
export function replaceRepoById(list: Repository[], id: string, updated: Repository): Repository[] {
  return list.map(r => (r.id === id ? updated : r));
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
    toast.error(`Failed to pull ${repo.name}: ${actionErrorMessage(err)}`);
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
export async function syncRepoAction(ctx: RepoActionContext): Promise<void> {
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
export async function switchToSSHAction(ctx: RepoActionContext): Promise<void> {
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
