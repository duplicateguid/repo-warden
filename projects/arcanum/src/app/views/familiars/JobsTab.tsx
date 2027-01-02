import { JobDetails } from '../../components/jobs/JobDetails';
import { commandSlotsInUse, unfinishedOf, type WaitingSessions } from '../../components/jobs/jobModel';
import { JobTable } from '../../components/jobs/JobTable';
import { refreshJobs } from '../../components/jobs/jobStore';
import { MAX_AGENT_SESSIONS, MAX_FIX_JOBS, MAX_RUNNING_COMMAND_JOBS } from '../../api/generated/jobValues';
import type { JobRuntime, Repository } from '../../api/client';
import { TOOLBAR_SECONDARY } from '../../lib/controls';
import { SkinSlot } from '../../skins/SkinSlot';
import { useJobsTab } from './useJobsTab';

const LOADING_TEXT = 'Reading jobs…';
export const RETENTION_TEXT =
  'Jobs keep running when this page is closed and when Arcanum restarts. They do not survive a reboot. Finished jobs are kept for 14 days, and no more than 200.';
export const EMPTY_TEXT = 'No jobs yet';
/** What makes a job, and where it is started. */
const SOURCES: ReadonlyArray<readonly [what: string, where: string]> = [
  ['Agent sessions', 'started from the Instructions tab'],
  ['Fixes of CVEs', "started from a repository's Security tab"],
  ['Commands', 'such as build, deploy and validate, from a repository, Fleet Operations or Clusters'],
  ['Cantrips', 'run on a repository'],
];
const NO_REPOS: ReadonlyArray<Pick<Repository, 'id' | 'name'>> = [];

/** `pueue 4.0.5, ready`, or why jobs cannot run. */
export function runtimeText({ version, running, reason }: JobRuntime): string {
  const name = version ? `pueue ${version}` : 'pueue';
  if (reason) return `${name}: ${reason}`;
  return `${name}, ${running ? 'ready' : 'starts with the first job'}`;
}

/** In place of the tables while there are no jobs: what shows up here. */
function Empty() {
  return (
    <div className="mx-auto max-w-lg py-6 text-[13px] text-[var(--arc-text-primary)]">
      <h2 className="text-center text-sm font-semibold">{EMPTY_TEXT}</h2>
      <p className="mt-1 text-center text-xs text-[var(--arc-text-secondary)]">Work that Arcanum runs in the background shows up here:</p>
      <ul className="mt-3 flex flex-col gap-1.5">
        {SOURCES.map(([what, where]) => (
          <li key={what}>
            <span className="font-medium">{what}</span> <span className="text-[var(--arc-text-secondary)]">{where}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

/**
 * The Familiars page's jobs: the filter over the Running and Recent tables,
 * beside the selected job's details. The filter and the selection are the URL's.
 */
export function JobsTab({ repos = NO_REPOS, waiting }: Readonly<{
  repos?: ReadonlyArray<Pick<Repository, 'id' | 'name'>>;
  /** The sessions whose agent waits for the user. */
  waiting?: WaitingSessions;
}>) {
  const { jobs, running, recent, selected, runtime, loaded, error, now, show, set } = useJobsTab(waiting);
  if (!loaded) return <p className="px-4 py-3 text-sm text-[var(--arc-text-secondary)]">{LOADING_TEXT}</p>;
  const select = (id: string) => set({ job: id });
  const table = { repos, waiting, selected: selected?.id, onSelect: select, now };
  // A list that could not be read is not an empty one.
  const empty = jobs.length === 0 && !error;

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-end gap-3 border-b border-[var(--arc-border)] px-4 py-2">
        <SkinSlot name="jobFilter" jobs={jobs} waiting={waiting} selected={show} onSelect={(next) => set({ show: next })} />
        <div className="ml-auto flex flex-col items-end gap-0.5 text-xs text-[var(--arc-text-secondary)]">
          <span>Sessions: {unfinishedOf(jobs, 'session')} of {MAX_AGENT_SESSIONS} · Fixes: {unfinishedOf(jobs, 'fix')} of {MAX_FIX_JOBS}</span>
          <span>Commands: {commandSlotsInUse(jobs)} of {MAX_RUNNING_COMMAND_JOBS} slots</span>
          {runtime && <span>Runtime: {runtimeText(runtime)}</span>}
        </div>
      </div>
      {error && (
        <div role="alert" className="flex items-center gap-3 px-4 py-2 text-sm text-[var(--arc-text-primary)]">
          <span>{error}</span>
          <button type="button" onClick={() => void refreshJobs()} className={TOOLBAR_SECONDARY}>Retry</button>
        </div>
      )}
      {/* A size container, so that the pane is never taller than the room it sticks in. */}
      <div className="flex-1 overflow-y-auto px-4 py-3 [container-type:size]">
        <div className="flex items-start gap-3">
          <div className="flex min-w-0 flex-1 flex-col gap-4">
            {empty ? (
              <Empty />
            ) : (
              <>
                <JobTable {...table} title="Running" jobs={running} empty="Nothing is running." />
                <JobTable {...table} title="Recent" jobs={recent} empty="No finished jobs." />
              </>
            )}
            <p className="text-xs text-[var(--arc-text-tertiary)]">{RETENTION_TEXT}</p>
          </div>
          {selected && (
            <JobDetails job={selected} jobs={jobs} repos={repos} waiting={waiting} now={now} className="sticky top-0 max-h-[100cqh] w-[340px] shrink-0 overflow-y-auto" />
          )}
        </div>
      </div>
    </div>
  );
}
