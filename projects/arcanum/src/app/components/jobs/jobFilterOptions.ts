import type { Job } from '../../api/client';
import { JOB_FILTER_LABELS, JOB_FILTERS, matchesFilter, type JobFilter } from './jobModel';

export const JOB_FILTER_GROUP_LABEL = 'Filter jobs';

/** What a job filter presenter renders from and calls back into. */
export interface JobFilterProps {
  jobs: ReadonlyArray<Job>;
  selected: JobFilter;
  onSelect: (filter: JobFilter) => void;
}

export interface JobFilterOption {
  filter: JobFilter;
  label: string;
  count: number;
  pressed: boolean;
  choose: () => void;
}

export function jobFilterOptions({ jobs, selected, onSelect }: Readonly<JobFilterProps>): JobFilterOption[] {
  return JOB_FILTERS.map((filter) => ({
    filter,
    label: JOB_FILTER_LABELS[filter],
    count: jobs.filter((job) => matchesFilter(job, filter)).length,
    pressed: selected === filter,
    choose: () => onSelect(filter),
  }));
}
