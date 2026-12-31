import type { Job, JobState } from '../../api/client';
import { formatRelativeTime } from '../../lib/relativeTime';

/** How long after its end a job is still listed in the header's tray. */
export const JUST_ENDED_MS = 5 * 60_000;

/** The filters of the Jobs tab, by their value in the address. */
export const JOB_FILTERS = ['all', 'running', 'failed'] as const;
export type JobFilter = (typeof JOB_FILTERS)[number];

export const JOB_FILTER_LABELS: Record<JobFilter, string> = { all: 'All', running: 'Running', failed: 'Failed' };

const STATE_LABELS: Record<JobState, string> = {
  queued: 'queued',
  running: 'running',
  done: 'done',
  failed: 'failed',
  cancelled: 'cancelled',
  interrupted: 'interrupted',
};

const COMMAND_KINDS: ReadonlySet<string> = new Set(['command', 'cantrip']);
const SECONDS_PER_MINUTE = 60;
const SECONDS_PER_HOUR = 3600;

/** Not finished yet: waiting for a slot, or running. */
export const isUnfinished = ({ state }: Job) => state === 'queued' || state === 'running';

const isFailed = ({ state }: Job) => state === 'failed' || state === 'interrupted';

export function matchesFilter(job: Job, filter: JobFilter): boolean {
  if (filter === 'running') return isUnfinished(job);
  if (filter === 'failed') return isFailed(job);
  return true;
}

const finishedMs = (job: Job) => Date.parse(job.finishedAt ?? job.createdAt);

/** The unfinished jobs, in the API's order, and the finished ones, last ended first. */
export function splitJobs(jobs: ReadonlyArray<Job>): { running: Job[]; recent: Job[] } {
  return {
    running: jobs.filter(isUnfinished),
    recent: jobs.filter((job) => !isUnfinished(job)).sort((a, b) => finishedMs(b) - finishedMs(a)),
  };
}

export const justEnded = (job: Job, now: number) => !isUnfinished(job) && now - finishedMs(job) < JUST_ENDED_MS;

/** How many commands and cantrips are running, which share one limit. */
export const commandSlotsInUse = (jobs: ReadonlyArray<Job>) =>
  jobs.filter((job) => job.state === 'running' && COMMAND_KINDS.has(job.kind)).length;

/** What a job's state reads as; a running job with steps names the one it is at. */
export function stateText(job: Job): string {
  if (job.state === 'running' && job.steps.length > 0) {
    const at = job.steps.findIndex((step) => step.state === 'running');
    if (at >= 0) return `step ${at + 1} of ${job.steps.length}: ${job.steps[at].name}`;
  }
  if (job.state === 'failed' && job.exitCode !== undefined) return `failed · exit ${job.exitCode}`;
  return STATE_LABELS[job.state];
}

/** `0:14`, `12:40`, `1:02:03`. */
export function formatDuration(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const hours = Math.floor(total / SECONDS_PER_HOUR);
  const minutes = Math.floor((total % SECONDS_PER_HOUR) / SECONDS_PER_MINUTE);
  const seconds = String(total % SECONDS_PER_MINUTE).padStart(2, '0');
  return hours > 0 ? `${hours}:${String(minutes).padStart(2, '0')}:${seconds}` : `${minutes}:${seconds}`;
}

/** How long a job has run, or waited if it has not started. */
export function elapsed(job: Job, now: number): string {
  const from = Date.parse(job.startedAt ?? job.createdAt);
  const to = job.finishedAt ? Date.parse(job.finishedAt) : now;
  return formatDuration(to - from);
}

/** `4:02` while unfinished; `3:10 · 20m ago` once finished. */
export function timeText(job: Job, now: number): string {
  if (isUnfinished(job)) return elapsed(job, now);
  return `${elapsed(job, now)} · ${formatRelativeTime(job.finishedAt ?? job.createdAt)}`;
}

/** The repository a job works on, as the dashboard names it. */
export function targetName(job: Job, repos: ReadonlyArray<{ id: string; name: string }>): string {
  if (!job.repoId) return '—';
  return repos.find((repo) => repo.id === job.repoId)?.name ?? job.repoId;
}
