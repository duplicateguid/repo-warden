import { Sparkles } from 'lucide-react';
import { FixWorkflowPanel } from './FixWorkflowPanel';
import type { SecurityFix } from './useSecurityFix';

/** Starts a fix for the selected CVEs; hidden while none is selected. */
export function FixButton({ fix, selectedCount }: Readonly<{ fix: SecurityFix; selectedCount: number }>) {
  if (selectedCount === 0) return null;
  return (
    <button
      onClick={fix.start}
      disabled={fix.status !== 'idle' && fix.status !== 'failed' && fix.status !== 'done'}
      className="flex items-center gap-1 px-2 py-1 rounded-sm text-[10px] font-medium bg-[var(--arc-accent-purple)]/15 text-[var(--arc-accent-purple)] hover:bg-[var(--arc-accent-purple)]/25 border border-[var(--arc-accent-purple)]/30 disabled:opacity-40 transition-all"
    >
      <Sparkles className="w-3 h-3" /> {fix.status === 'failed' ? 'Retry' : 'Fix'} {selectedCount} CVE{selectedCount > 1 ? 's' : ''}
    </button>
  );
}

/** The fix run under the results; hidden until there is one. */
export function FixPanel({ fix }: Readonly<{ fix: SecurityFix }>) {
  if (fix.status === 'idle') return null;
  return (
    <FixWorkflowPanel
      status={fix.status}
      steps={fix.steps}
      output={fix.output}
      prURL={fix.prURL}
      stalled={fix.stalled}
      failedStep={fix.failedStep}
      worktreePath={fix.worktreePath}
      onRetryConnection={fix.retryConnection}
      onClearStaleState={fix.clear}
      onCancel={fix.cancel}
      onResume={fix.resume}
      onRestart={fix.restart}
    />
  );
}
