import { useState, type ReactNode } from 'react';
import { cn } from '@loom/utils';
import { toast } from 'sonner';
import { api, type Job } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { errorMessage } from '../../lib/errorMessage';
import { JobGlyph } from './JobGlyph';
import { elapsed, isUnfinished, stateText, targetName } from './jobModel';
import { JobOutputPanel } from './JobOutputPanel';
import { labelClass } from './JobTable';
import { refreshJobs } from './jobStore';

export const CANCEL_FAILED = 'Failed to cancel the job';
export const DISMISS_FAILED = 'Failed to dismiss the job';

function Section({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <section>
      <h3 className="mb-1.5 border-b border-[var(--arc-border)] pb-1 text-[10.5px] font-semibold uppercase tracking-[0.08em] text-[var(--arc-text-secondary)]">{title}</h3>
      {children}
    </section>
  );
}

/** Cancel while the job is unfinished, Dismiss once it has ended. */
function JobAction({ job }: Readonly<{ job: Job }>) {
  const [busy, setBusy] = useState(false);
  const unfinished = isUnfinished(job);
  const act = async () => {
    setBusy(true);
    try {
      await (unfinished ? api.cancelJob(job.id) : api.deleteJob(job.id));
    } catch (err) {
      toast.error(errorMessage(err, unfinished ? CANCEL_FAILED : DISMISS_FAILED));
    }
    await refreshJobs();
    setBusy(false);
  };
  return (
    <button type="button" disabled={busy} onClick={() => void act()} className={accentAction(unfinished ? 'red' : 'cyan', 'sm')}>
      {unfinished ? 'Cancel' : 'Dismiss'}
    </button>
  );
}

const startedAt = (job: Job) =>
  job.startedAt ? `started ${new Date(job.startedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}` : 'not started';

/** The details pane of the selected job: its state, its output, and what can be done. */
export function JobDetails({ job, repos, now, className }: Readonly<{
  job: Job;
  repos: ReadonlyArray<{ id: string; name: string }>;
  now: number;
  className?: string;
}>) {
  return (
    <aside aria-label="Job details" className={cn('flex flex-col gap-3.5 rounded-lg border border-[var(--arc-border)] bg-[var(--arc-bg-surface)] px-4 py-3 text-[13px] text-[var(--arc-text-primary)]', className)}>
      <div>
        <h2 className={cn('break-words text-[15px] font-semibold', labelClass(job))}>{job.label}</h2>
        <p className="text-xs text-[var(--arc-text-secondary)]">{`${job.kind} · ${targetName(job, repos)} · ${startedAt(job)}`}</p>
      </div>
      <Section title="State">
        <div className="flex items-center gap-2">
          <div role="status" className="flex items-center gap-2">
            <JobGlyph state={job.state} />
            <span className="font-medium">{stateText(job)}</span>
          </div>
          <span className="tabular-nums text-[var(--arc-text-secondary)]">{elapsed(job, now)}</span>
          <span className="flex-1" />
          {/* Keyed, so that one job's request does not grey another's button. */}
          <JobAction key={job.id} job={job} />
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
      <Section title="Output">
        {/* Keyed, so that each job has a stream and a scroll position of its own. */}
        <JobOutputPanel key={job.id} job={job} />
      </Section>
    </aside>
  );
}
