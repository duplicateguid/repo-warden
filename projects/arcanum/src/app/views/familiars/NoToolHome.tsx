import type { InstructionsReport } from '../../api/client';
import { EmptyState } from '../../components/instructions/EmptyState';
import { Headline } from '../../components/instructions/Headline';
import { KindFilter } from '../../components/instructions/KindFilter';
import { NO_COUNT } from '../../components/instructions/kindFilterOptions';
import { SetupStrip } from '../../components/instructions/SetupStrip';

const nothing = () => {};

/**
 * What both tabs show when neither tool is set up here: the filters and the
 * headline greyed, why, and what could be installed.
 */
export function NoToolHome({ report, onInstalled }: Readonly<{ report: InstructionsReport; onInstalled: () => void }>) {
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-[var(--arc-border)] px-4 py-2">
        <KindFilter findings={[]} selected={null} onSelect={nothing} unavailable />
        <Headline tokens={NO_COUNT} tool="claude" className="opacity-35" />
      </div>
      <div className="flex-1 overflow-y-auto px-4 py-3">
        <EmptyState homes={Object.values(report.homes)} />
      </div>
      <SetupStrip checkedAt={report.checkedAt} onInstalled={onInstalled} />
    </div>
  );
}
