import type { Job, JobKind, JobState } from '../../api/client';
import { formatRelativeTime } from '../../lib/relativeTime';
import { TOTAL_STEPS as FIX_STEPS } from '../security/securityFixSteps';

/** How long after its end a job is still listed in the header's tray. */
export const JUST_ENDED_MS = 5 * 60_000;

/** The filters of the Jobs tab, by their value in the address. */
export const JOB_FILTERS = ['all', 'running', 'needs-you', 'agent', 'failed'] as const;
export type JobFilter = (typeof JOB_FILTERS)[number];

export const JOB_FILTER_LABELS: Record<JobFilter, string> = {
  all: 'All',
  running: 'Running',
  'needs-you': 'Needs you',
  agent: 'Agent',
  failed: 'Failed',
};

/** What a job's mark shows: its state, or that its agent waits for the user. */
export type JobLook = JobState | 'needs-you';

/** The ids of the agent sessions that wait for the user. */
export type WaitingSessions = ReadonlySet<string>;
const NONE_WAITING: WaitingSessions = new Set();

const STATE_LABELS: Record<JobState, string> = {
  queued: 'queued',
  running: 'running',
  done: 'done',
  failed: 'failed',
  cancelled: 'cancelled',
  interrupted: 'interrupted',
};

const COMMAND_KINDS: ReadonlySet<JobKind> = new Set<JobKind>(['command', 'cantrip']);
const AGENT_KINDS: ReadonlySet<JobKind> = new Set<JobKind>(['session', 'fix']);
const SECONDS_PER_MINUTE = 60;
const SECONDS_PER_HOUR = 3600;

/** Not finished yet: waiting for a slot, or running. */
export const isUnfinished = ({ state }: Job) => state === 'queued' || state === 'running';

const isFailed = ({ state }: Job) => state === 'failed' || state === 'interrupted';

/** Whether the agent of a running session waits for the user. */
export const needsYou = (job: Job, waiting: WaitingSessions) =>
  isUnfinished(job) && job.session?.id !== undefined && waiting.has(job.session.id);

/** Every agent session that the user ended counts as cancelled, which is how most of them end. */
const isEndedSession = ({ kind, state }: Job) => kind === 'session' && (state === 'done' || state === 'cancelled');

export function jobLook(job: Job, waiting: WaitingSessions = NONE_WAITING): JobLook {
  if (needsYou(job, waiting)) return 'needs-you';
  return isEndedSession(job) ? 'done' : job.state;
}

/** What a job is called beside its name: what an agent does is told by the name. */
export const kindText = ({ kind }: Job) => (AGENT_KINDS.has(kind) ? 'agent' : kind);

/**
 * Whether the conversation of an ended session can be gone on with: only Claude
 * takes the id of one, and not while another of the jobs runs it.
 */
export function canResumeJob(job: Job, jobs: ReadonlyArray<Job> = []): boolean {
  const { session } = job;
  if (!session?.id || session.tool !== 'claude' || isUnfinished(job)) return false;
  return !jobs.some((other) => isUnfinished(other) && other.session?.id === session.id);
}

export function matchesFilter(job: Job, filter: JobFilter, waiting: WaitingSessions = NONE_WAITING): boolean {
  switch (filter) {
    case 'all':
      return true;
    case 'running':
      return isUnfinished(job);
    case 'needs-you':
      return needsYou(job, waiting);
    case 'agent':
      return AGENT_KINDS.has(job.kind);
    case 'failed':
      return isFailed(job);
  }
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

/** How many jobs of a kind have not ended. */
export const unfinishedOf = (jobs: ReadonlyArray<Job>, kind: JobKind) =>
  jobs.filter((job) => job.kind === kind && isUnfinished(job)).length;

/** `PR 88`, from the address of a pull request. */
export function pullRequestName(url: string): string {
  const number = /\/(\d+)\/?$/.exec(url)?.[1];
  return number ? `PR ${number}` : 'pull request';
}

/** What a fix is at, or came to; undefined where its state says it all. */
function fixText({ state, steps, fix }: Job): string | undefined {
  const last = steps.at(-1);
  if (state === 'running' && fix && last) return `step ${fix.step} of ${FIX_STEPS}: ${last.name}`;
  if (state === 'failed' && fix && last) return `failed at step ${fix.step}: ${last.name}`;
  if (state !== 'done') return undefined;
  return fix?.prUrl ? `draft ${pullRequestName(fix.prUrl)}` : 'done · nothing changed';
}

/** What a job's state reads as; a running job with steps names the one it is at. */
export function stateText(job: Job, waiting: WaitingSessions = NONE_WAITING): string {
  if (needsYou(job, waiting)) return 'needs you';
  if (isEndedSession(job)) return 'ended';
  const fix = job.kind === 'fix' ? fixText(job) : undefined;
  if (fix) return fix;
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
