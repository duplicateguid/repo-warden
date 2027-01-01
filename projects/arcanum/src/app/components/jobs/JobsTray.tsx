import { useMemo } from 'react';
import { Link } from 'react-router';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@loom/ui/dropdown-menu';
import { Loader2, ListChecks } from 'lucide-react';
import type { Job } from '../../api/client';
import { accentAction, accentBadge, ACCENT_BORDER } from '../../lib/controls';
import { formatRelativeTime } from '../../lib/relativeTime';
import { familiarsLink } from '../familiar/familiarsLink';
import { JobGlyph } from './JobGlyph';
import { OPEN_TERMINAL_LABEL, RESUME_LABEL } from './JobActions';
import { canResumeJob, elapsed, isUnfinished, jobLook, justEnded, kindText, splitJobs, stateText, targetName, type WaitingSessions } from './jobModel';
import { useJobs } from './jobStore';
import { useShowSession } from './sessionDock';
import { useNow } from './useNow';

const TICK_MS = 1000;
/** With nothing running, the tray only has to notice that a job stops being new. */
const IDLE_TICK_MS = 15_000;
export const ALL_JOBS_LABEL = 'All jobs in Familiars';

type Repos = ReadonlyArray<{ id: string; name: string }>;

/** The one thing to do with an agent session from here, beside its row. */
function SessionItem({ job, jobs }: Readonly<{ job: Job; jobs: ReadonlyArray<Job> }>) {
  const show = useShowSession();
  if (job.kind !== 'session') return null;
  const running = isUnfinished(job);
  if (!running && !canResumeJob(job, jobs)) return null;
  const label = running ? OPEN_TERMINAL_LABEL : RESUME_LABEL;
  return (
    <DropdownMenuItem
      aria-label={`${label}: ${job.label}`}
      className={`${accentAction('purple', 'sm')} mr-3 shrink-0`}
      onSelect={() => show(running ? 'open' : 'resume', job)}
    >
      {label}
    </DropdownMenuItem>
  );
}

interface TrayRowProps {
  job: Job;
  jobs: ReadonlyArray<Job>;
  repos: Repos;
  waiting?: WaitingSessions;
  now: number;
  linked: boolean;
}

function TrayRow({ job, jobs, repos, waiting, now, linked }: Readonly<TrayRowProps>) {
  const content = (
    <>
      <JobGlyph state={jobLook(job, waiting)} />
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium">{job.label}</span>
        <span className="block truncate text-[11.5px] text-[var(--arc-text-secondary)]">
          {`${kindText(job)} · ${targetName(job, repos)} · ${stateText(job, waiting)}`}
        </span>
      </span>
      <span className="text-[11.5px] tabular-nums text-[var(--arc-text-secondary)]">{elapsed(job, now)}</span>
    </>
  );
  const className = 'flex items-center gap-2.5 px-3 py-2';
  if (!linked) return <DropdownMenuItem className={className} onSelect={(e) => e.preventDefault()}>{content}</DropdownMenuItem>;
  return (
    <div className="flex items-center">
      <DropdownMenuItem asChild className={`${className} min-w-0 flex-1`}>
        <Link to={familiarsLink({ tab: 'jobs', job: job.id })}>{content}</Link>
      </DropdownMenuItem>
      <SessionItem job={job} jobs={jobs} />
    </div>
  );
}

/**
 * The jobs in the header: a button with a count, shown only while a job is
 * unfinished or has just ended, which opens a short list of them. Nothing
 * without the job runtime. Rows lead to the Jobs tab only where the Familiars
 * page exists (`linked`).
 */
export function JobsTray({ repos, waiting, linked }: Readonly<{ repos: Repos; waiting?: WaitingSessions; linked: boolean }>) {
  const { jobs, runtime } = useJobs();
  const busy = jobs.some(isUnfinished);
  const now = useNow(busy ? TICK_MS : IDLE_TICK_MS, jobs.length > 0);
  const { running, recent } = useMemo(() => splitJobs(jobs), [jobs]);
  const ended = recent.filter((job) => justEnded(job, now));
  if (!runtime?.present || running.length + ended.length === 0) return null;

  const last = recent[0];
  const count = running.length || ended.length;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          className={`inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full border px-2.5 text-xs ${ACCENT_BORDER.purple} ${accentBadge('purple')}`}
        >
          {busy ? <Loader2 aria-hidden="true" className="h-3 w-3 animate-spin motion-reduce:animate-none" /> : <ListChecks aria-hidden="true" className="h-3 w-3" />}
          Jobs <b className="tabular-nums">{count}</b>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" aria-label="Jobs" className="w-[400px] border-[var(--arc-border)] bg-[var(--arc-bg-surface)] p-0 text-[13px] text-[var(--arc-text-primary)]">
        {[...running, ...ended].map((job) => (
          <TrayRow key={job.id} job={job} jobs={jobs} repos={repos} waiting={waiting} now={now} linked={linked} />
        ))}
        <div className="flex items-center gap-3 border-t border-[var(--arc-border)] px-3 py-2 text-xs text-[var(--arc-text-secondary)]">
          {last && <span className="truncate">{`Last finished: ${last.label}, ${formatRelativeTime(last.finishedAt ?? last.createdAt)}`}</span>}
          {linked && (
            <DropdownMenuItem asChild className="ml-auto shrink-0 p-0 text-xs underline underline-offset-2">
              <Link to={familiarsLink({ tab: 'jobs' })}>{ALL_JOBS_LABEL}</Link>
            </DropdownMenuItem>
          )}
        </div>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
