import { useEffect, useRef, useState } from 'react';
import { Check, Loader2, Clock, X, ExternalLink, ChevronDown, ChevronUp, AlertTriangle, RefreshCw, Trash2, Play, RotateCcw, FolderOpen } from 'lucide-react';
import type { FixStatus, FixProgress } from './types';
import { MONO_FONT } from '../../lib/session-output';

interface FixWorkflowPanelProps {
  status: FixStatus;
  steps: FixProgress[];
  output: string[];
  prURL: string | null;
  stalled?: boolean;
  failedStep?: number;
  worktreePath?: string;
  onRetryConnection?: () => void;
  onClearStaleState?: () => void;
  onCancel: () => void;
  onResume?: () => void;
  onRestart?: () => void;
}

const STEP_LABELS = [
  'Create worktree',
  'Analyze CVEs',
  'Apply fixes',
  'Commit & push',
  'Verify fixes',
  'Create PR',
];

function StepStatusIcon({ status }: Readonly<{ status: FixProgress['status'] }>) {
  switch (status) {
    case 'complete':
      return <Check className="w-3.5 h-3.5 text-[var(--arc-accent-green)]" />;
    case 'running':
      return <Loader2 className="w-3.5 h-3.5 text-[var(--arc-accent-cyan)] animate-spin" />;
    case 'failed':
      return <X className="w-3.5 h-3.5 text-[var(--arc-accent-red)]" />;
    case 'pending':
    default:
      return <Clock className="w-3.5 h-3.5 text-[var(--arc-text-muted)]" />;
  }
}

function stepTextColor(status: FixProgress['status']): string {
  switch (status) {
    case 'complete':
      return 'text-[var(--arc-accent-green)]';
    case 'running':
      return 'text-[var(--arc-accent-cyan)]';
    case 'failed':
      return 'text-[var(--arc-accent-red)]';
    case 'pending':
    default:
      return 'text-[var(--arc-text-muted)]';
  }
}

/** Header label reflecting whether the fix run completed, failed, or is in progress. */
export function fixProgressLabel(isDone: boolean, isFailed: boolean): string {
  if (isDone) return '✅ Fix Complete';
  if (isFailed) return '❌ Fix Failed';
  return '🔧 Fix in Progress';
}

export function FixWorkflowPanel({ status, steps, output, prURL, stalled, failedStep, worktreePath, onRetryConnection, onClearStaleState, onCancel, onResume, onRestart }: Readonly<FixWorkflowPanelProps>) {
  const [collapsed, setCollapsed] = useState(false);
  const outputEndRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    outputEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [output.length]);

  const isRunning = status !== 'idle' && status !== 'done' && status !== 'failed';
  const isDone = status === 'done';
  const isFailed = status === 'failed';

  const displaySteps: FixProgress[] = STEP_LABELS.map((label, i) => {
    const step = steps.find(s => s.step === i);
    return step || { step: i, status: 'pending', message: label };
  });

  return (
    <div className="border-t border-[var(--arc-border)] bg-[var(--arc-bg-alt)]">
      {/* Header */}
      <button
        onClick={() => setCollapsed(c => !c)}
        className="w-full flex items-center justify-between px-4 py-2 hover:bg-[var(--arc-bg-hover)] transition-colors"
      >
        <div className="flex items-center gap-2">
          <span className="text-[11px] font-medium text-[var(--arc-text-primary)]">
            {fixProgressLabel(isDone, isFailed)}
          </span>
          {isRunning && <Loader2 className="w-3 h-3 text-[var(--arc-accent-cyan)] animate-spin" />}
        </div>
        {collapsed ? <ChevronUp className="w-3.5 h-3.5 text-[var(--arc-text-muted)]" /> : <ChevronDown className="w-3.5 h-3.5 text-[var(--arc-text-muted)]" />}
      </button>

      {!collapsed && (
        <div className="px-4 pb-3 space-y-3">
          {/* Step tracker */}
          <div className="flex items-center gap-1 flex-wrap">
            {displaySteps.map((step, i) => (
              <div key={step.step} className="flex items-center gap-1">
                {i > 0 && (
                  <div className={`w-4 h-px ${step.status === 'pending' ? 'bg-[var(--arc-border)]' : 'bg-[var(--arc-accent-green)]/50'}`} />
                )}
                <div className={`flex items-center gap-1 ${stepTextColor(step.status)}`}>
                  <StepStatusIcon status={step.status} />
                  <span className="text-[10px] font-medium whitespace-nowrap">{STEP_LABELS[i]}</span>
                </div>
              </div>
            ))}
          </div>

          {/* Stalled warning */}
          {stalled && (
            <div className="flex items-start gap-2 bg-[var(--arc-accent-gold)]/10 border border-[var(--arc-accent-gold)]/20 rounded-sm px-3 py-2">
              <AlertTriangle className="w-3.5 h-3.5 text-[var(--arc-accent-gold)] mt-0.5 shrink-0" />
              <div className="flex-1 min-w-0">
                <p className="text-[11px] text-[var(--arc-text-secondary)]">
                  Fix appears stalled — the service may have restarted.
                </p>
                <div className="flex items-center gap-2 mt-1.5">
                  {onRetryConnection && (
                    <button
                      onClick={onRetryConnection}
                      className="flex items-center gap-1 px-2 py-0.5 rounded-sm text-[10px] font-medium text-[var(--arc-accent-cyan)] bg-[var(--arc-accent-cyan)]/10 hover:bg-[var(--arc-accent-cyan)]/20 border border-[var(--arc-accent-cyan)]/30 transition-all"
                    >
                      <RefreshCw className="w-3 h-3" />
                      Retry
                    </button>
                  )}
                  {onClearStaleState && (
                    <button
                      onClick={onClearStaleState}
                      className="flex items-center gap-1 px-2 py-0.5 rounded-sm text-[10px] font-medium text-[var(--arc-accent-red)] bg-[var(--arc-accent-red)]/10 hover:bg-[var(--arc-accent-red)]/20 border border-[var(--arc-accent-red)]/30 transition-all"
                    >
                      <Trash2 className="w-3 h-3" />
                      Clear &amp; Reset
                    </button>
                  )}
                </div>
              </div>
            </div>
          )}

          {/* Output area */}
          {output.length > 0 && (
            <div
              className="max-h-[400px] overflow-y-auto bg-[var(--arc-bg-deep)] rounded-sm p-2 border border-[var(--arc-border)]"
              style={{ fontFamily: MONO_FONT }}
            >
              {output.map((line, i) => (
                <div key={i} className="text-[10px] text-[var(--arc-text-secondary)] leading-relaxed whitespace-pre-wrap break-all">
                  {line}
                </div>
              ))}
              <div ref={outputEndRef} />
            </div>
          )}

          {/* A fix that succeeds makes a pull request, unless there was nothing to put in it */}
          {isDone && !prURL && (
            <p className="text-[11px] text-[var(--arc-text-secondary)]">
              Nothing was changed, so there is no pull request.
            </p>
          )}

          {/* Worktree path (shown on failure for manual intervention) */}
          {isFailed && worktreePath && (
            <div className="flex items-start gap-2 bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] rounded-sm px-3 py-2">
              <FolderOpen className="w-3.5 h-3.5 text-[var(--arc-text-muted)] mt-0.5 shrink-0" />
              <div className="flex-1 min-w-0">
                <p className="text-[10px] text-[var(--arc-text-muted)]">Worktree preserved for manual inspection:</p>
                <p className="text-[10px] text-[var(--arc-text-secondary)] break-all mt-0.5" style={{ fontFamily: MONO_FONT }}>
                  {worktreePath}
                </p>
              </div>
            </div>
          )}

          {/* Actions */}
          <div className="flex items-center gap-2">
            {isRunning && (
              <button
                onClick={onCancel}
                className="px-2.5 py-1 rounded-sm text-[10px] font-medium text-[var(--arc-accent-red)] bg-[var(--arc-accent-red)]/10 hover:bg-[var(--arc-accent-red)]/20 border border-[var(--arc-accent-red)]/30 transition-all"
              >
                Cancel
              </button>
            )}
            {isFailed && onResume && failedStep && (
              <button
                onClick={onResume}
                className="flex items-center gap-1 px-2.5 py-1 rounded-sm text-[10px] font-medium text-[var(--arc-accent-cyan)] bg-[var(--arc-accent-cyan)]/10 hover:bg-[var(--arc-accent-cyan)]/20 border border-[var(--arc-accent-cyan)]/30 transition-all"
              >
                <Play className="w-3 h-3" />
                Resume from step {failedStep}
              </button>
            )}
            {isFailed && onRestart && (
              <button
                onClick={onRestart}
                className="flex items-center gap-1 px-2.5 py-1 rounded-sm text-[10px] font-medium text-[var(--arc-text-secondary)] bg-[var(--arc-bg-hover)] hover:bg-[var(--arc-border)] border border-[var(--arc-border)] transition-all"
              >
                <RotateCcw className="w-3 h-3" />
                Restart from scratch
              </button>
            )}
            {prURL && (
              <a
                href={prURL}
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center gap-1 px-2.5 py-1 rounded-sm text-[10px] font-medium text-[var(--arc-accent-cyan)] bg-[var(--arc-accent-cyan)]/10 hover:bg-[var(--arc-accent-cyan)]/20 border border-[var(--arc-accent-cyan)]/30 transition-all"
              >
                <ExternalLink className="w-3 h-3" />
                View PR
              </a>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
