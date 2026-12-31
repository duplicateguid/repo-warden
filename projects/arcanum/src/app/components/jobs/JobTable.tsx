import { cn } from '@loom/utils';
import type { Job } from '../../api/client';
import { JobGlyph } from './JobGlyph';
import { stateText, targetName, timeText } from './jobModel';

const HEADER = 'border-b border-[var(--arc-border)] px-2 py-1.5 text-left text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--arc-text-secondary)]';
const CELL = 'truncate border-b border-[var(--arc-border)]/40 px-2 py-1.5';

export interface JobTableProps {
  title: string;
  jobs: ReadonlyArray<Job>;
  repos: ReadonlyArray<{ id: string; name: string }>;
  selected: string | undefined;
  onSelect: (id: string) => void;
  now: number;
  empty: string;
}

/** A command's label is the command line, so it is set in the code font. */
export const labelClass = (job: Job) => (job.kind === 'command' ? 'font-mono text-[11.5px]' : 'font-medium');

function JobRow({ job, repos, selected, onSelect, now }: Readonly<Pick<JobTableProps, 'repos' | 'onSelect' | 'now'> & { job: Job; selected: boolean }>) {
  return (
    // The button in the first cell is what a keyboard reaches; a click anywhere on the row is for a mouse.
    <tr
      onClick={() => onSelect(job.id)}
      className={cn('cursor-pointer hover:bg-[var(--arc-bg-hover)]', selected && 'bg-[var(--arc-bg-hover)] shadow-[inset_3px_0_0_var(--arc-accent-purple)]')}
    >
      <td className={CELL}>
        <span className="inline-block w-[76px] text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--arc-text-secondary)]">{job.kind}</span>
        <button type="button" aria-pressed={selected} className={cn('max-w-full truncate align-bottom text-left', labelClass(job))}>
          {job.label}
        </button>
      </td>
      <td className={CELL}>{targetName(job, repos)}</td>
      <td className={CELL}>
        <span className="inline-flex items-center gap-2">
          <JobGlyph state={job.state} />
          {stateText(job)}
        </span>
      </td>
      <td className={cn(CELL, 'text-right tabular-nums text-[var(--arc-text-secondary)]')}>{timeText(job, now)}</td>
    </tr>
  );
}

/** One table of the Jobs tab, under its heading. */
export function JobTable({ title, jobs, repos, selected, onSelect, now, empty }: Readonly<JobTableProps>) {
  return (
    <section>
      <h2 className="mb-1 text-center text-[11px] font-semibold uppercase tracking-[0.1em] text-[var(--arc-text-secondary)]">
        {title} ({jobs.length})
      </h2>
      {jobs.length === 0 ? (
        <p className="text-center text-xs text-[var(--arc-text-tertiary)]">{empty}</p>
      ) : (
        <table aria-label={title} className="w-full table-fixed border-separate border-spacing-0 text-[13px] text-[var(--arc-text-primary)]">
          <thead>
            <tr>
              <th scope="col" className={cn(HEADER, 'w-[40%]')}>Job</th>
              <th scope="col" className={cn(HEADER, 'w-[18%]')}>Target</th>
              <th scope="col" className={cn(HEADER, 'w-[24%]')}>State</th>
              <th scope="col" className={cn(HEADER, 'w-[18%] text-right')}>Time</th>
            </tr>
          </thead>
          <tbody>
            {jobs.map((job) => (
              <JobRow key={job.id} job={job} repos={repos} selected={job.id === selected} onSelect={onSelect} now={now} />
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
