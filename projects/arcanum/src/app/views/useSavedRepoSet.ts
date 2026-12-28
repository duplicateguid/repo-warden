import { useCallback, useRef, useState } from 'react';
import { toast } from 'sonner';
import { api } from '../api/client';
import { errorMessage } from '../lib/errorMessage';

/** The config lists of repository ids that the dashboard changes one toggle at a time. */
export type SavedRepoListKey = 'pinned_repos' | 'auto_sync_excluded_repos';

interface RepoToggle { repoId: string; member: boolean }

function withMembership(set: Set<string>, id: string, member: boolean): Set<string> {
  const next = new Set(set);
  if (member) next.add(id);
  else next.delete(id);
  return next;
}

function removePending(pending: RepoToggle[], toggle: RepoToggle): void {
  const idx = pending.indexOf(toggle);
  if (idx >= 0) pending.splice(idx, 1);
}

/** Confirmed server set with the still-pending toggles re-applied in order. */
function reconcile(confirmed: Set<string>, pending: RepoToggle[]): Set<string> {
  return pending.reduce((acc, t) => withMembership(acc, t.repoId, t.member), new Set(confirmed));
}

/**
 * A set of repository ids kept in the config under `configKey`. `addVerb` and
 * `removeVerb` name the two directions of a toggle in the message of a failed save.
 */
export function useSavedRepoSet(configKey: SavedRepoListKey, addVerb: string, removeVerb: string) {
  const [ids, setIds] = useState<Set<string>>(new Set());
  const idsRef = useRef<Set<string>>(ids);
  const confirmedRef = useRef<Set<string>>(new Set());
  const pendingRef = useRef<RepoToggle[]>([]);
  const confirmedSavesRef = useRef(0);
  const queueRef = useRef<Promise<void>>(Promise.resolve());
  const apply = useCallback((next: Set<string>) => {
    idsRef.current = next;
    setIds(next);
  }, []);

  /**
   * Call before reading the config, then pass the list read to the returned function. It
   * keeps the toggles not yet saved, and ignores the list if a save was confirmed since the
   * read began: the list may predate that save, and the next one would write it back.
   */
  const beginLoad = useCallback(() => {
    const savesAtStart = confirmedSavesRef.current;
    return (saved: readonly string[]) => {
      if (confirmedSavesRef.current !== savesAtStart) return;
      confirmedRef.current = new Set(saved);
      apply(reconcile(confirmedRef.current, pendingRef.current));
    };
  }, [apply]);

  // Saves are serialized so the daemon applies whole-list writes in order. Each save sends the
  // latest intended set at send time; on failure the UI falls back to the last confirmed server
  // set plus toggles that are still pending, so it never disagrees with the server once drained.
  const toggle = useCallback(async (repoId: string) => {
    const wasMember = idsRef.current.has(repoId);
    const change: RepoToggle = { repoId, member: !wasMember };
    pendingRef.current.push(change);
    apply(withMembership(idsRef.current, repoId, change.member));
    const run = async () => {
      const payload = new Set(idsRef.current);
      try {
        await api.updateConfig({ [configKey]: Array.from(payload) });
        confirmedRef.current = payload;
        confirmedSavesRef.current += 1;
        removePending(pendingRef.current, change);
      } catch (err) {
        removePending(pendingRef.current, change);
        apply(reconcile(confirmedRef.current, pendingRef.current));
        toast.error(`Failed to ${wasMember ? removeVerb : addVerb} repo: ${errorMessage(err)}`);
      }
    };
    const next = queueRef.current.then(run);
    queueRef.current = next;
    await next;
  }, [apply, configKey, addVerb, removeVerb]);

  return { ids, beginLoad, toggle };
}
