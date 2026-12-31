/** The Tarot job filter: the parchment cards of the state filter. */
import { cn } from '@loom/utils';
import { JOB_FILTER_GROUP_LABEL, jobFilterOptions, type JobFilterProps } from '../../components/jobs/jobFilterOptions';
import { paperClassName } from '../primitives/cardParts';

export function JobFilter(props: Readonly<JobFilterProps>) {
  return (
    <div role="group" aria-label={JOB_FILTER_GROUP_LABEL} className="flex flex-wrap items-end gap-2 pb-1">
      {jobFilterOptions(props).map(({ filter, label, count, pressed, choose }) => (
        <button
          key={filter}
          type="button"
          onClick={choose}
          aria-pressed={pressed}
          aria-label={`${label} ${count}`}
          // `data-pinned` is the card finish's gilt rim (skins/tarot-cards.css).
          data-pinned={pressed || undefined}
          className={cn(paperClassName(true), 'arc-state-card flex w-[76px] shrink-0 flex-col items-center gap-0.5 rounded-md px-1 pt-1.5 pb-1 text-[var(--arc-text-primary)]')}
        >
          <span className="arc-state-count text-[17px] font-semibold leading-tight lining-nums tabular-nums">{count}</span>
          <span className="whitespace-nowrap text-[9px] font-semibold uppercase leading-tight tracking-[0.06em]">{label}</span>
        </button>
      ))}
    </div>
  );
}
