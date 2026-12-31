import { cn } from '@loom/utils';
import type { InstructionTool } from '../../api/client';
import { TOOL_LABELS } from './instructionRows';
import { NUMERALS } from './tableCells';

const SMALL = 'text-xs font-normal text-[var(--arc-text-muted)]';

/** The large figure beside the filters: what every session of a tool starts with. */
export function Headline({
  tokens,
  tool,
  budget,
  className,
}: Readonly<{
  tokens: string;
  tool: InstructionTool;
  /** The weight budget of the report, named in the title. */
  budget?: number;
  className?: string;
}>) {
  const title = budget === undefined ? undefined : `Weight budget: ${budget.toLocaleString('en-US')} tokens`;
  return (
    <p title={title} className={cn('ml-auto text-right text-[var(--arc-text-primary)]', className)}>
      <span className="block text-xl font-semibold leading-tight">
        <span className={SMALL}>about </span>
        <span className={NUMERALS}>{tokens}</span>
        <span className={SMALL}> tokens</span>
      </span>
      <span className={`block ${SMALL}`}>of your instructions start every {TOOL_LABELS[tool]} session</span>
    </p>
  );
}
