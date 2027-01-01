/**
 * The agent sessions that Arcanum runs in jobs, among the rows of the Sessions
 * tab. A session is told by its tool's id, which the job and the list of live
 * sessions both have. One that is not listed, since it has ended or its tool keeps
 * no list, gets a row of its own.
 */
import type { Familiar, FamiliarsResponse, Job } from '../../api/client';
import { isUnfinished } from '../jobs/jobModel';
import { byUrgency } from './familiarRows';

type Repos = ReadonlyArray<{ id: string; name: string }>;

const JOB_ROW_PREFIX = 'job:';

/** The ids of the sessions that wait for the user. */
export function waitingSessions(data: FamiliarsResponse | null): ReadonlySet<string> {
  const rows = data ? [...data.rows, ...data.unattached] : [];
  return new Set(rows.flatMap(({ session }) => (session?.status === 'waiting' ? [session.id] : [])));
}

/** What tells a session from the next: one that was resumed has several jobs. */
const sessionKey = (job: Job) => job.session?.id ?? job.id;

/** The last job of each session, by its key. `jobs` are newest first. */
function lastJobs(jobs: ReadonlyArray<Job>): Map<string, Job> {
  const last = new Map<string, Job>();
  for (const job of jobs) {
    if (job.kind === 'session' && !last.has(sessionKey(job))) last.set(sessionKey(job), job);
  }
  return last;
}

/** The row of a session that is not listed as live. An ended one is parked: it waits to be resumed or dismissed. */
function jobRow(key: string, job: Job, repos: Repos): Familiar {
  const repo = repos.find(({ id }) => id === job.repoId);
  return {
    id: `${JOB_ROW_PREFIX}${key}`,
    state: isUnfinished(job) ? 'active' : 'parked',
    stateSince: job.finishedAt ?? job.startedAt ?? job.createdAt,
    origin: job.session?.tool === 'claude' ? 'claude-cli' : 'unknown',
    repoId: repo?.id,
    repoName: repo?.name,
    job,
  };
}

/** The rows with the jobs of their sessions, and a row for each session that has none. */
export function withSessionJobs(data: FamiliarsResponse, jobs: ReadonlyArray<Job>, repos: Repos): FamiliarsResponse {
  const last = lastJobs(jobs);
  if (last.size === 0) return data;
  // A session whose job has ended and that is live was resumed elsewhere.
  const withJob = (row: Familiar): Familiar => {
    const job = row.session && last.get(row.session.id);
    return job && isUnfinished(job) ? { ...row, job } : row;
  };
  const listed = new Set([...data.rows, ...data.unattached].map((row) => row.session?.id));
  const own = [...last].filter(([key]) => !listed.has(key)).map(([key, job]) => jobRow(key, job, repos));
  const merge = (rows: ReadonlyArray<Familiar>, added: ReadonlyArray<Familiar>) =>
    added.length === 0 ? rows.map(withJob) : [...rows.map(withJob), ...added].sort(byUrgency);
  return {
    ...data,
    available: data.available || own.length > 0,
    rows: merge(data.rows, own.filter((row) => row.repoId)),
    unattached: merge(data.unattached, own.filter((row) => !row.repoId)),
  };
}
