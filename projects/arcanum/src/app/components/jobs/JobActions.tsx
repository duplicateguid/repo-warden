import { useState } from 'react';
import { toast } from 'sonner';
import { api, type Job } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { errorMessage } from '../../lib/errorMessage';
import { canResumeJob, isUnfinished } from './jobModel';
import { refreshJobs } from './jobStore';
import { askDock } from './sessionDock';

export const CANCEL_FAILED = 'Failed to cancel the job';
export const END_FAILED = 'Failed to end the session';
export const DISMISS_FAILED = 'Failed to dismiss the job';
export const OPEN_TERMINAL_LABEL = 'Open terminal';
export const RESUME_LABEL = 'Resume';

interface Stop {
  label: string;
  failure: string;
  run: (job: Job) => Promise<unknown>;
}

async function dismiss(job: Job): Promise<void> {
  await api.deleteJob(job.id);
  askDock('forget', job);
}

/** What takes the job out of the way: ending it, or dismissing one that has ended. */
function stopOf(job: Job): Stop {
  if (!isUnfinished(job)) return { label: 'Dismiss', failure: DISMISS_FAILED, run: dismiss };
  const run = ({ id }: Job) => api.cancelJob(id);
  return job.kind === 'session' ? { label: 'End', failure: END_FAILED, run } : { label: 'Cancel', failure: CANCEL_FAILED, run };
}

/** What the terminal can do for an agent session: show a running one, or go on with an ended one. */
function SessionAction({ job, jobs }: Readonly<{ job: Job; jobs?: ReadonlyArray<Job> }>) {
  if (isUnfinished(job)) {
    return (
      <button type="button" onClick={() => askDock('open', job)} className={accentAction('purple', 'sm')}>
        {OPEN_TERMINAL_LABEL}
      </button>
    );
  }
  if (!canResumeJob(job, jobs)) return null;
  return (
    <button type="button" onClick={() => askDock('resume', job)} className={accentAction('purple', 'sm')}>
      {RESUME_LABEL}
    </button>
  );
}

/**
 * The buttons of a job, on the Familiars page. Key it by the job, so that one
 * job's request does not grey another's button. `jobs` are all there are.
 */
export function JobActions({ job, jobs }: Readonly<{ job: Job; jobs?: ReadonlyArray<Job> }>) {
  const [busy, setBusy] = useState(false);
  const { label, failure, run } = stopOf(job);
  const stop = async () => {
    setBusy(true);
    try {
      await run(job);
    } catch (err) {
      toast.error(errorMessage(err, failure));
    }
    await refreshJobs();
    setBusy(false);
  };
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {job.kind === 'session' && <SessionAction job={job} jobs={jobs} />}
      <button type="button" disabled={busy} onClick={() => void stop()} className={accentAction(isUnfinished(job) ? 'red' : 'cyan', 'sm')}>
        {label}
      </button>
    </div>
  );
}
