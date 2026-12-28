import { useCallback, useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';
import type { FixProgress, FixStatus } from './types';
import { applyFailedResume, buildFixStepsFromBackend, deriveRestoredFixState, finalizeSteps } from './securityFixSteps';
import { api } from '../../api/client';

const HEARTBEAT_TIMEOUT = 5 * 60_000; // 5 minutes — the agent CLI can be silent for long stretches

export interface SecurityFix {
  status: FixStatus;
  steps: FixProgress[];
  output: string[];
  stalled: boolean;
  prURL: string | null;
  failedStep: number | undefined;
  worktreePath: string | undefined;
  start: () => Promise<void>;
  resume: () => Promise<void>;
  restart: () => Promise<void>;
  cancel: () => Promise<void>;
  /** Discard the saved fix and its worktree. */
  clear: () => Promise<void>;
  retryConnection: () => void;
  /** Load the running or saved fix, and follow it if it is still running. */
  restore: (isCancelled: () => boolean) => Promise<void>;
}

/** One repository's fix run: its progress, its output, and the actions on it. */
export function useSecurityFix(repoId: string, selectedCves: ReadonlySet<string>): SecurityFix {
  const [status, setStatus] = useState<FixStatus>('idle');
  const [output, setOutput] = useState<string[]>([]);
  const [steps, setSteps] = useState<FixProgress[]>([]);
  const [stalled, setStalled] = useState(false);
  const [prURL, setPrURL] = useState<string | null>(null);
  const [failedStep, setFailedStep] = useState<number | undefined>();
  const [worktreePath, setWorktreePath] = useState<string | undefined>();
  const heartbeatRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const abortRef = useRef<(() => void) | null>(null);

  // Connect to SSE to resume streaming a running fix.
  const followFix = useCallback(() => {
    abortRef.current?.();

    const clearHeartbeat = () => {
      if (heartbeatRef.current) {
        clearTimeout(heartbeatRef.current);
        heartbeatRef.current = null;
      }
    };

    const resetHeartbeat = () => {
      clearHeartbeat();
      heartbeatRef.current = setTimeout(() => {
        setStalled(true);
      }, HEARTBEAT_TIMEOUT);
    };

    resetHeartbeat();

    const abort = api.streamSecurityFixStatus(repoId, {
      onStep: (data) => {
        resetHeartbeat();
        setStatus(data.status as FixStatus);
        setSteps(buildFixStepsFromBackend(data.step));
        setFailedStep(undefined); // Clear while running.
      },
      onOutput: (line) => {
        resetHeartbeat();
        setOutput(prev => [...prev, line]);
      },
      onDone: (data) => {
        clearHeartbeat();
        const finalStatus = data.status === 'done' ? 'done' : 'failed';
        setStatus(finalStatus);
        if (data.prURL) setPrURL(data.prURL);
        if (data.error) setOutput(prev => [...prev, `Error: ${data.error}`]);
        setSteps(prev => {
          const { steps: settled, failedStepNumber } = finalizeSteps(prev, finalStatus);
          if (failedStepNumber !== undefined) {
            setFailedStep(failedStepNumber); // 1-based step number
          }
          return settled;
        });
        abortRef.current = null;
      },
      onError: () => {
        clearHeartbeat();
        // SSE disconnected — the backend fix continues running.
        // Don't mark as failed; the state will be restored on next mount.
        abortRef.current = null;
      },
      onHeartbeat: () => {
        resetHeartbeat();
      },
    });

    abortRef.current = () => {
      clearHeartbeat();
      abort();
    };
  }, [repoId]);

  // Cleanup SSE on unmount.
  useEffect(() => {
    return () => {
      abortRef.current?.();
      if (heartbeatRef.current) clearTimeout(heartbeatRef.current);
    };
  }, []);

  const restore = useCallback(async (isCancelled: () => boolean) => {
    try {
      const fixState = await api.getSecurityFixState(repoId);
      if (isCancelled()) return;
      const restored = deriveRestoredFixState(fixState);
      if (!restored) return;
      setStatus(restored.status);
      if (restored.output) setOutput(restored.output);
      if (restored.prUrl) setPrURL(restored.prUrl);
      if (restored.error) setOutput(prev => [...prev, `Error: ${restored.error}`]);
      if (restored.step) setSteps(buildFixStepsFromBackend(restored.step));
      if (restored.worktreePath) setWorktreePath(restored.worktreePath);
      if (restored.failedStep) {
        setFailedStep(restored.failedStep);
        setSteps(prev => applyFailedResume(prev, restored.failedStep!));
      }
      if (restored.shouldResume) followFix();
    } catch {
      // no fix state available
    }
  }, [repoId, followFix]);

  /** Forget everything shown about the last run, except the stall warning. */
  const resetRun = useCallback((nextSteps: FixProgress[]) => {
    setSteps(nextSteps);
    setOutput([]);
    setPrURL(null);
    setFailedStep(undefined);
    setWorktreePath(undefined);
  }, []);

  const start = useCallback(async () => {
    if (selectedCves.size === 0) return;
    try {
      setStatus('creating_worktree');
      setStalled(false);
      resetRun(buildFixStepsFromBackend(1));
      await api.triggerSecurityFix(repoId, Array.from(selectedCves));

      // Subscribe to SSE for live updates — reuse shared handler.
      followFix();
    } catch {
      setStatus('failed');
      setOutput(prev => [...prev, 'Failed to start fix workflow']);
    }
  }, [repoId, selectedCves, resetRun, followFix]);

  const resume = useCallback(async () => {
    try {
      setStatus('creating_worktree');
      setStalled(false);
      setFailedStep(undefined);
      // Keep existing output to show history.
      await api.triggerSecurityFix(repoId, Array.from(selectedCves), { resume: true });
      followFix();
    } catch {
      setStatus('failed');
      setOutput(prev => [...prev, 'Failed to resume fix workflow']);
    }
  }, [repoId, selectedCves, followFix]);

  const restart = useCallback(async () => {
    try {
      setStatus('creating_worktree');
      setStalled(false);
      resetRun(buildFixStepsFromBackend(1));
      await api.triggerSecurityFix(repoId, Array.from(selectedCves), { restart: true });
      followFix();
    } catch {
      setStatus('failed');
      setOutput(prev => [...prev, 'Failed to restart fix workflow']);
    }
  }, [repoId, selectedCves, resetRun, followFix]);

  const disconnect = useCallback(() => {
    abortRef.current?.();
    abortRef.current = null;
  }, []);

  const clear = useCallback(async () => {
    disconnect();
    try {
      await api.clearSecurityFixState(repoId);
    } catch {
      toast.error('Failed to clear fix state');
    }
    setStalled(false);
    setStatus('idle');
    resetRun([]);
  }, [repoId, disconnect, resetRun]);

  const cancel = useCallback(async () => {
    disconnect();
    try { await api.cancelSecurityFix(repoId); } catch { /* best effort */ }
    setStatus('idle');
    setSteps([]);
    setOutput([]);
    setFailedStep(undefined);
    setWorktreePath(undefined);
  }, [repoId, disconnect]);

  const retryConnection = useCallback(() => {
    setStalled(false);
    followFix();
  }, [followFix]);

  return {
    status, steps, output, stalled, prURL, failedStep, worktreePath,
    start, resume, restart, cancel, clear, retryConnection, restore,
  };
}
