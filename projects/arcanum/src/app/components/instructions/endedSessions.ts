/** Which agent session worked in a repository last, for the findings there. */
import type { Job } from '../../api/client';
import { splitJobs } from '../jobs/jobModel';

/** The job of the session that ended last in each repository, by the repository's id. */
export type EndedSessions = ReadonlyMap<string, Job>;

/** A session whose agent never started did no work: it failed, and no program of it exited. */
const didWork = ({ state, exitCode }: Job) => state !== 'failed' || exitCode !== undefined;

/** As far back as jobs are kept. */
export function lastEndedSessions(jobs: ReadonlyArray<Job>): EndedSessions {
  const last = new Map<string, Job>();
  for (const job of splitJobs(jobs).recent) {
    if (job.kind === 'session' && job.repoId && didWork(job) && !last.has(job.repoId)) last.set(job.repoId, job);
  }
  return last;
}
