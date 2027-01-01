import { cn } from '@loom/utils';
import { Ban, Check, CircleAlert, X } from 'lucide-react';
import { StateGlyph } from '../familiar/StateGlyph';
import type { JobLook } from './jobModel';

const ICON = 'h-3 w-3 shrink-0';

/** The mark of a job's state. The state is always written beside it. */
export function JobGlyph({ state }: Readonly<{ state: JobLook }>) {
  switch (state) {
    case 'needs-you':
      return (
        <span aria-hidden="true" className="flex h-3 w-3 shrink-0 items-center justify-center">
          <StateGlyph state="needs-you" />
        </span>
      );
    case 'queued':
      return <span aria-hidden="true" className={cn(ICON, 'rounded-full border-2 border-[var(--arc-text-tertiary)]')} />;
    case 'running':
      return <span aria-hidden="true" className={cn(ICON, 'rounded-full bg-[var(--arc-accent-green)]')} />;
    case 'done':
      return <Check aria-hidden="true" className={cn(ICON, 'text-[var(--arc-accent-green)]')} />;
    case 'failed':
      return <X aria-hidden="true" className={cn(ICON, 'text-[var(--arc-accent-red)]')} />;
    case 'cancelled':
      return <Ban aria-hidden="true" className={cn(ICON, 'text-[var(--arc-text-tertiary)]')} />;
    case 'interrupted':
      return <CircleAlert aria-hidden="true" className={cn(ICON, 'text-[var(--arc-accent-orange)]')} />;
  }
}
