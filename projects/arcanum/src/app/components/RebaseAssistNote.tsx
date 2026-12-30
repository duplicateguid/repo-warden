import { Loader2 } from 'lucide-react';
import { cn } from '@loom/utils';
import { useRebaseAssist } from '../context/RebaseAssistContext';
import { accentAction, accentBadge } from '../lib/controls';

export const AGENT_AT_WORK = 'Agent resolving conflicts';
export const CANCEL_AGENT = 'Cancel the agent';

/** That an agent is resolving a rebase of this repository, and the control to stop it. */
export function RebaseAssistNote({ repoId, className }: Readonly<{ repoId: string; className?: string }>) {
  const { jobs, cancelling, cancel } = useRebaseAssist();
  const job = jobs.get(repoId);
  if (!job) return null;
  const stopping = cancelling.has(repoId);
  return (
    <div className={cn('flex flex-wrap items-center gap-1.5 text-[11px]', className)}>
      <span role="status" className={cn(accentBadge('purple'), 'inline-flex items-center gap-1 rounded-sm border px-2 py-1')} title={job.files.join('\n')}>
        <Loader2 aria-hidden="true" className="h-3 w-3 shrink-0 animate-spin" />
        {stopping ? 'Cancelling the agent…' : AGENT_AT_WORK}
      </span>
      <button
        type="button"
        aria-label={CANCEL_AGENT}
        title="Stop the agent and roll the rebase back"
        disabled={stopping}
        onClick={(e) => { e.stopPropagation(); cancel(repoId); }}
        className={cn(accentAction('red', 'sm'), 'relative z-10')}
      >
        Cancel
      </button>
    </div>
  );
}
