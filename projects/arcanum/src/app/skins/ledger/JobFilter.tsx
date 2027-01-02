/** The Ledger job filter: a pill per filter, with its count. */
import { Pill } from '../../components/familiar/Pill';
import { JOB_FILTER_GROUP_LABEL, jobFilterOptions, type JobFilterProps } from '../../components/jobs/jobFilterOptions';

export function JobFilter(props: Readonly<JobFilterProps>) {
  return (
    <div role="group" aria-label={JOB_FILTER_GROUP_LABEL} className="flex flex-wrap items-center gap-1">
      {jobFilterOptions(props).map(({ filter, label, count, pressed, choose }) => (
        <Pill key={filter} pressed={pressed} onClick={choose}>
          {label} {count}
        </Pill>
      ))}
    </div>
  );
}
