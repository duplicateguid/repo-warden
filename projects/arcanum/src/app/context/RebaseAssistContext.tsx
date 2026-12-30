import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { toast } from 'sonner';
import { api, type RebaseAssistJob } from '../api/client';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { errorMessage } from '../lib/errorMessage';
import {
  NOTIFICATION_REBASE_HANDED_OVER,
  NOTIFICATION_REBASE_RESOLVED,
  NOTIFICATION_REBASE_ROLLED_BACK,
} from '../lib/notification-types';

/** The branch the server reports for a checkout in the middle of a rebase. */
export const DETACHED_BRANCH = 'HEAD';

export interface RebaseAssist {
  /** By repo id, the jobs that an agent has: queued or resolving. */
  jobs: ReadonlyMap<string, RebaseAssistJob>;
  /** Repo ids whose job the user has cancelled, while the server still reports it. */
  cancelling: ReadonlySet<string>;
  cancel: (repoId: string) => void;
}

const NO_ASSIST: RebaseAssist = { jobs: new Map(), cancelling: new Set(), cancel: () => {} };

const RebaseAssistContext = createContext<RebaseAssist>(NO_ASSIST);

function agentHasIt(job: RebaseAssistJob | undefined): job is RebaseAssistJob {
  return job?.status === 'queued' || job?.status === 'resolving';
}

/** `map` with the entry of `key` set to `value`, or dropped; `map` itself when that changes nothing. */
function withEntry<V>(map: ReadonlyMap<string, V>, key: string, value: V | undefined): ReadonlyMap<string, V> {
  if (value === undefined && !map.has(key)) return map;
  const next = new Map(map);
  if (value === undefined) next.delete(key);
  else next.set(key, value);
  return next;
}

/**
 * Holds which repositories have an agent resolving a rebase. The server has no
 * list of them, so it asks for those that are in the middle of a rebase, and for
 * any that an assisted rebase event names.
 */
export function RebaseAssistProvider({ repositories, children }: Readonly<{
  repositories: ReadonlyArray<{ id: string; branch: string }>;
  children: ReactNode;
}>) {
  const [jobs, setJobs] = useState<ReadonlyMap<string, RebaseAssistJob>>(() => new Map());
  /** By repo id, the `startedAt` of the job that was cancelled. */
  const [cancelled, setCancelled] = useState<ReadonlyMap<string, string>>(() => new Map());
  // Only the latest read of a repository may publish, so a slow one cannot undo it.
  const reads = useRef(new Map<string, number>());

  const read = useCallback((repoId: string) => {
    const seq = (reads.current.get(repoId) ?? 0) + 1;
    reads.current.set(repoId, seq);
    api.getRebaseAssist(repoId)
      .then(({ job }) => {
        if (reads.current.get(repoId) !== seq) return;
        setJobs((prev) => withEntry(prev, repoId, agentHasIt(job) ? job : undefined));
      })
      .catch(() => { /* the next event or load asks again */ });
  }, []);

  const rebasing = repositories.filter((r) => r.branch === DETACHED_BRANCH).map((r) => r.id).join('\n');
  useEffect(() => {
    if (rebasing) rebasing.split('\n').forEach(read);
  }, [rebasing, read]);

  // Bursts reach the handler as their last event only, so read all that may be concerned.
  useLiveRefresh(
    [NOTIFICATION_REBASE_HANDED_OVER, NOTIFICATION_REBASE_RESOLVED, NOTIFICATION_REBASE_ROLLED_BACK],
    (notification) => {
      const ids = new Set([...jobs.keys(), ...rebasing.split('\n'), notification?.repoId ?? '']);
      ids.delete('');
      ids.forEach(read);
    },
    { debounceMs: 100 },
  );

  const cancel = useCallback((repoId: string) => {
    const startedAt = jobs.get(repoId)?.startedAt;
    if (startedAt === undefined) return;
    setCancelled((prev) => withEntry(prev, repoId, startedAt));
    api.cancelRebaseAssist(repoId)
      .catch((err) => {
        setCancelled((prev) => withEntry(prev, repoId, undefined));
        toast.error(`Failed to cancel the agent: ${errorMessage(err)}`);
      })
      .finally(() => read(repoId));
  }, [jobs, read]);

  const value = useMemo<RebaseAssist>(() => ({
    jobs,
    cancelling: new Set([...cancelled].filter(([id, at]) => jobs.get(id)?.startedAt === at).map(([id]) => id)),
    cancel,
  }), [jobs, cancelled, cancel]);

  return <RebaseAssistContext.Provider value={value}>{children}</RebaseAssistContext.Provider>;
}

export function useRebaseAssist(): RebaseAssist {
  return useContext(RebaseAssistContext);
}
