/** A row of the lists of proposals, and the heading over them. */
import type { ReactNode } from 'react';
import { Visible } from './hiddenText';

export const MUTED = 'text-[var(--arc-text-muted)]';
export const LIST_HEADING = 'text-[11px] font-semibold uppercase tracking-[0.1em] text-[var(--arc-text-secondary)]';

export function ProposalRow({ name, sub, status, action }: Readonly<{ name: string; sub: string; status?: string; action?: ReactNode }>) {
  return (
    <li className="flex items-center gap-3 border-b border-[var(--arc-border)] px-2 py-1.5 last:border-b-0">
      <span className="min-w-0 flex-1">
        <span className="block break-words font-medium">
          <Visible text={name} />
        </span>
        <span className={`block text-[11.5px] ${MUTED}`}>{sub}</span>
      </span>
      {status && <span className={MUTED}>{status}</span>}
      {action}
    </li>
  );
}
