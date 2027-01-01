import type { FixProgress, FixStatus } from './types';

export const TOTAL_STEPS = 6;

/**
 * Resolve a step's final status once a fix run finishes. The last step is marked
 * failed when the run did not complete; otherwise running/complete steps settle
 * to complete (on success) or failed (a still-running step on failure).
 */
export function finalizeFixStep(
  step: FixProgress,
  index: number,
  total: number,
  finalStatus: 'done' | 'failed',
): FixProgress {
  if (index === total - 1 && finalStatus !== 'done') {
    return { ...step, status: 'failed' };
  }
  if (step.status === 'running' || step.status === 'complete') {
    if (finalStatus === 'done') return { ...step, status: 'complete' };
    if (step.status === 'running') return { ...step, status: 'failed' };
  }
  return step;
}

/** Mark steps before the failed step complete and the failed step itself failed. */
export function markStepsForFailedResume(step: FixProgress, index: number, failedStep: number): FixProgress {
  if (index < failedStep - 1) return { ...step, status: 'complete' };
  if (index === failedStep - 1) return { ...step, status: 'failed' };
  return step;
}

/**
 * Settle all steps to their terminal state when a fix run finishes, and report
 * the 1-based number of the step that was still running on failure (if any).
 */
export function finalizeSteps(
  prev: FixProgress[],
  finalStatus: 'done' | 'failed',
): { steps: FixProgress[]; failedStepNumber?: number } {
  const runningStepIdx = prev.findIndex(s => s.status === 'running');
  const failedStepNumber = finalStatus === 'failed' && runningStepIdx >= 0 ? runningStepIdx + 1 : undefined;
  return {
    steps: prev.map((s, i) => finalizeFixStep(s, i, prev.length, finalStatus)),
    failedStepNumber,
  };
}

/** Rebuild steps for a resumed-but-failed fix: complete the earlier steps, fail the failed one. */
export function applyFailedResume(prev: FixProgress[], failedStep: number): FixProgress[] {
  return prev.map((s, i) => markStepsForFailedResume(s, i, failedStep));
}

export function buildFixStepsFromBackend(backendStep: number): FixProgress[] {
  const currentIndex = backendStep - 1;
  return Array.from({ length: TOTAL_STEPS }, (_, step) => {
    if (step < currentIndex) return { step, status: 'complete', message: '' };
    if (step === currentIndex) return { step, status: 'running', message: '' };
    return { step, status: 'pending', message: '' };
  });
}

/** The steps of a fix that succeeded, whichever of them were seen running. */
export function completedFixSteps(): FixProgress[] {
  return buildFixStepsFromBackend(TOTAL_STEPS + 1);
}

export function isRunningFixStatus(status: string): boolean {
  return ['creating_worktree', 'analyzing', 'fixing', 'committing', 'verifying', 'creating_pr'].includes(status);
}

export type RestoredFixState = {
  status: FixStatus;
  output?: string[];
  prUrl?: string;
  error?: string;
  step?: number;
  worktreePath?: string;
  failedStep?: number;
  shouldResume: boolean;
};

export function deriveRestoredFixState(fixState: {
  status: string;
  output?: string[];
  prUrl?: string;
  error?: string;
  step?: number;
  worktreePath?: string;
} | null | undefined): RestoredFixState | null {
  if (!fixState || fixState.status === 'idle') return null;
  const failedStep = fixState.status === 'failed' && fixState.step ? fixState.step : undefined;
  return {
    status: fixState.status as FixStatus,
    output: fixState.output,
    prUrl: fixState.prUrl,
    error: fixState.error,
    step: fixState.step,
    worktreePath: fixState.worktreePath,
    failedStep,
    shouldResume: isRunningFixStatus(fixState.status),
  };
}
