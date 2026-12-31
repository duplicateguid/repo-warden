import { useEffect, useRef } from 'react';
import { api, type Job } from '../api/client';
import { isUnfinished } from '../components/jobs/jobModel';

export interface ResumedCommandOptions {
  /** The repository whose commands to look at; without one, the commands that have none. */
  repoId?: string;
  /** Picks among the commands that have not ended. */
  picks?: (job: Job) => boolean;
  /** Shows the command until it ends, or until `signal` says that the pane is gone. */
  resume: (job: Job, signal: AbortSignal) => Promise<void>;
}

/**
 * Looks once, when a pane appears, for the newest command that still runs as a
 * job, such as one that was started before the page was reloaded. Without the job
 * runtime there is none.
 */
export function useResumedCommand({ repoId, picks, resume }: ResumedCommandOptions): void {
  const latest = useRef({ picks, resume });
  useEffect(() => { latest.current = { picks, resume }; });

  useEffect(() => {
    const gone = new AbortController();
    const look = async () => {
      const { jobs } = await api.listJobs(repoId);
      if (gone.signal.aborted) return;
      const job = jobs.find(j => j.kind === 'command' && isUnfinished(j)
        && (j.repoId ?? '') === (repoId ?? '') && (latest.current.picks?.(j) ?? true));
      if (job) await latest.current.resume(job, gone.signal);
    };
    look().catch(() => { /* nothing to resume, or nobody left to show it to */ });
    return () => gone.abort();
  }, [repoId]);
}
