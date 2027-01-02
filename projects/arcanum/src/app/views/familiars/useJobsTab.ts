import { useEffect, useMemo } from 'react';
import type { Job } from '../../api/client';
import { isUnfinished, matchesFilter, splitJobs, type WaitingSessions } from '../../components/jobs/jobModel';
import { refreshJobRuntime, useJobs } from '../../components/jobs/jobStore';
import { useNow } from '../../components/jobs/useNow';
import { useFamiliarsParams } from './useFamiliarsParams';

const TICK_MS = 1000;
const IDLE_TICK_MS = 30_000;

/**
 * What the Jobs tab shows: the jobs of the URL's filter in two tables, and the
 * job of its `job` parameter, or else the first shown.
 */
export function useJobsTab(waiting?: WaitingSessions) {
  const { jobs, runtime, loaded, error } = useJobs();
  const { show, job: urlJob, set } = useFamiliarsParams();
  const now = useNow(jobs.some(isUnfinished) ? TICK_MS : IDLE_TICK_MS);
  // The daemon of the runtime may have been started since the header read it.
  useEffect(() => void refreshJobRuntime(), []);

  const { running, recent } = useMemo(() => splitJobs(jobs.filter((job) => matchesFilter(job, show, waiting))), [jobs, show, waiting]);
  const selected: Job | undefined = jobs.find((job) => job.id === urlJob) ?? running[0] ?? recent[0];

  return { jobs, running, recent, selected, runtime, loaded, error, now, show, set };
}
