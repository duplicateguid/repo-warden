import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { cn } from '@loom/utils';
import type { Job } from '../../api/client';
import { sessionPurpose } from '../familiar/familiarRows';
import { JobActions } from './JobActions';
import { JobGlyph } from './JobGlyph';
import { canResumeJob, elapsed, isUnfinished, jobLook, kindText, pullRequestName, stateText, targetName, type WaitingSessions } from './jobModel';
import { JobOutputPanel } from './JobOutputPanel';
import { labelClass } from './JobTable';

const NOTE = 'text-xs text-[var(--arc-text-secondary)]';
const LINK = 'text-[var(--arc-accent-cyan)] underline underline-offset-2';

function Section({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <section>
      <h3 className="mb-1.5 border-b border-[var(--arc-border)] pb-1 text-[10.5px] font-semibold uppercase tracking-[0.08em] text-[var(--arc-text-secondary)]">{title}</h3>
      {children}
    </section>
  );
}

const startedAt = (job: Job) =>
  job.startedAt ? `started ${new Date(job.startedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}` : 'not started';

/** What to do with an agent session, whose output is in its terminal. */
function sessionNote(job: Job, jobs: ReadonlyArray<Job>): string {
  if (isUnfinished(job)) return 'The agent runs in a terminal. Open it to answer, or leave it: it goes on without this page.';
  if (canResumeJob(job, jobs)) return 'Resume goes on with this conversation, in the same checkout.';
  return job.session?.tool === 'copilot' ? 'Copilot sessions cannot be resumed here.' : 'This session cannot be resumed from here.';
}

function SessionSection({ job, jobs }: Readonly<{ job: Job; jobs: ReadonlyArray<Job> }>) {
  const purpose = sessionPurpose(job);
  return (
    <Section title="Session">
      {purpose && <p className="mb-1">{`Started for “${purpose}”`}</p>}
      <p className={NOTE}>{sessionNote(job, jobs)}</p>
    </Section>
  );
}

/** What a fix came to, and where the rest of it is. */
function FixSection({ job }: Readonly<{ job: Job }>) {
  const prUrl = job.fix?.prUrl;
  return (
    <Section title="Fix">
      <div className="flex flex-col items-start gap-1">
        {prUrl && (
          <a href={prUrl} target="_blank" rel="noopener noreferrer" className={LINK}>
            {`Review draft ${pullRequestName(prUrl)}`}
          </a>
        )}
        {job.repoId && (
          <Link to={`/repo/${encodeURIComponent(job.repoId)}?tab=security`} className={LINK}>
            Open the Security tab
          </Link>
        )}
      </div>
    </Section>
  );
}

/** A session prints to its terminal; only one that failed has something to say here, such as why it did not start. */
const hasOutput = ({ kind, state }: Job) => kind !== 'session' || state === 'failed';

/** The details pane of the selected job: its state, its output, and what can be done. */
export function JobDetails({ job, jobs, repos, waiting, now, className }: Readonly<{
  job: Job;
  /** All the jobs there are. */
  jobs: ReadonlyArray<Job>;
  waiting?: WaitingSessions;
  repos: ReadonlyArray<{ id: string; name: string }>;
  now: number;
  className?: string;
}>) {
  return (
    <aside aria-label="Job details" className={cn('flex flex-col gap-3.5 rounded-lg border border-[var(--arc-border)] bg-[var(--arc-bg-surface)] px-4 py-3 text-[13px] text-[var(--arc-text-primary)]', className)}>
      <div>
        <h2 className={cn('break-words font-semibold', labelClass(job), job.kind !== 'command' && 'text-[15px]')}>{job.label}</h2>
        <p className="text-xs text-[var(--arc-text-secondary)]">{`${kindText(job)} · ${targetName(job, repos)} · ${startedAt(job)}`}</p>
      </div>
      <Section title="State">
        <div className="flex flex-wrap items-center gap-2">
          <div role="status" className="flex items-center gap-2">
            <JobGlyph state={jobLook(job, waiting)} />
            <span className="font-medium">{stateText(job, waiting)}</span>
          </div>
          <span className="tabular-nums text-[var(--arc-text-secondary)]">{elapsed(job, now)}</span>
          <div className="ml-auto">
            <JobActions key={job.id} job={job} jobs={jobs} />
          </div>
        </div>
        {job.steps.length > 0 && (
          <ol aria-label="Steps" className="mt-2 text-xs text-[var(--arc-text-secondary)]">
            {job.steps.map((step) => (
              <li key={step.name} className="flex items-center gap-2">
                <JobGlyph state={step.state} />
                {step.name} <span className="sr-only">{step.state}</span>
              </li>
            ))}
          </ol>
        )}
      </Section>
      {job.kind === 'session' && <SessionSection job={job} jobs={jobs} />}
      {job.kind === 'fix' && <FixSection job={job} />}
      {hasOutput(job) && (
        <Section title="Output">
          {/* Keyed, so that each job has a stream and a scroll position of its own. */}
          <JobOutputPanel key={job.id} job={job} />
        </Section>
      )}
    </aside>
  );
}
