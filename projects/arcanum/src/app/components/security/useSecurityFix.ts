import { useCallback, useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';
import { followFixStream } from './fixStream';
import type { FixProgress, FixStatus } from './types';
import {
  applyFailedResume,
  buildFixStepsFromBackend,
  completedFixSteps,
  deriveRestoredFixState,
  finalizeSteps,
  type RestoredFixState,
} from './securityFixSteps';
import { useClearingWatch, type SavedFixState } from './useClearingWatch';
import { api, ApiError } from '../../api/client';

/** How long nothing may arrive, not even a heartbeat, before the fix counts as stalled. */
const STALL_TIMEOUT_MS = 5 * 60_000;
/** The answer to a clear that the server refuses. */
const CONFLICT_STATUS = 409;

/** What the output says of a fix that did not start, with the server's reason if it gave one. */
function startFailure(action: 'start' | 'resume' | 'restart', error: unknown): string {
  const reason = error instanceof ApiError ? `: ${error.message}` : '';
  return `Failed to ${action} fix workflow${reason}`;
}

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
  /** Discard the saved fix and its worktree. The status is `clearing` from the request until it is done. */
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
  /** True until the server has answered a request to clear. */
  const [requestingClear, setRequestingClear] = useState(false);
  const [prURL, setPrURL] = useState<string | null>(null);
  const [failedStep, setFailedStep] = useState<number | undefined>();
  const [worktreePath, setWorktreePath] = useState<string | undefined>();
  /** Stops following the current fix; null while none is followed. */
  const unfollowRef = useRef<(() => void) | null>(null);
  const mountedRef = useRef(false);

  const unfollow = useCallback(() => {
    unfollowRef.current?.();
    unfollowRef.current = null;
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      unfollow();
    };
  }, [unfollow]);

  /** The running or saved fix, or null when there is none or it cannot be read. */
  const readSavedRun = useCallback(async (): Promise<RestoredFixState | null> => {
    try {
      return deriveRestoredFixState(await api.getSecurityFixState(repoId));
    } catch {
      return null;
    }
  }, [repoId]);

  const showSavedRun = useCallback((saved: RestoredFixState) => {
    setStatus(saved.status);
    if (saved.output) setOutput(saved.output);
    if (saved.prUrl) setPrURL(saved.prUrl);
    if (saved.error) setOutput(prev => [...prev, `Error: ${saved.error}`]);
    if (saved.step) setSteps(buildFixStepsFromBackend(saved.step));
    if (saved.worktreePath) setWorktreePath(saved.worktreePath);
    if (saved.failedStep) {
      setFailedStep(saved.failedStep);
      setSteps(prev => applyFailedResume(prev, saved.failedStep!));
    }
  }, []);

  /** Settle the steps of a fix that ended in the step last shown as running. */
  const settleSteps = useCallback((finalStatus: 'done' | 'failed') => {
    if (finalStatus === 'done') {
      setSteps(completedFixSteps());
      return;
    }
    setSteps(prev => {
      const { steps: settled, failedStepNumber } = finalizeSteps(prev, finalStatus);
      if (failedStepNumber !== undefined) {
        setFailedStep(failedStepNumber); // 1-based step number
      }
      return settled;
    });
  }, []);

  /**
   * Show the end of a fix whose last steps were missed, from its saved state.
   * Without one, or when it is already of a newer run, settle the steps shown.
   */
  const showUnseenEnd = useCallback(async (finalStatus: 'done' | 'failed') => {
    let dropped = false;
    unfollowRef.current = () => { dropped = true; };
    const saved = await readSavedRun();
    if (dropped) return;
    unfollowRef.current = null;
    if (saved && !saved.shouldResume) showSavedRun(saved);
    else settleSteps(finalStatus);
  }, [readSavedRun, showSavedRun, settleSteps]);

  // Follow a running fix over SSE, across broken connections.
  const followFix = useCallback(() => {
    unfollow();
    // A request that was under way when the tab closed must not start this.
    if (!mountedRef.current) return;

    // Runs on while the stream reconnects, so a daemon that stays away shows up.
    let stallTimer: ReturnType<typeof setTimeout> | undefined;
    const restartStallTimer = () => {
      clearTimeout(stallTimer);
      stallTimer = setTimeout(() => setStalled(true), STALL_TIMEOUT_MS);
    };
    restartStallTimer();

    const stop = followFixStream(repoId, {
      onAlive: () => {
        setStalled(false);
        restartStallTimer();
      },
      onStep: (data) => {
        setStatus(data.status as FixStatus);
        setSteps(buildFixStepsFromBackend(data.step));
        setFailedStep(undefined); // Clear while running.
      },
      onOutput: (line, replayed) => {
        setOutput(prev => (replayed ? [line] : [...prev, line]));
      },
      onDone: (data, stepKnown) => {
        clearTimeout(stallTimer);
        setStalled(false);
        const finalStatus = data.status === 'done' ? 'done' : 'failed';
        setStatus(finalStatus);
        if (data.prURL) setPrURL(data.prURL);
        if (data.error) setOutput(prev => [...prev, `Error: ${data.error}`]);
        unfollowRef.current = null;
        if (stepKnown) settleSteps(finalStatus);
        else void showUnseenEnd(finalStatus);
      },
    });

    unfollowRef.current = () => {
      clearTimeout(stallTimer);
      stop();
    };
  }, [repoId, unfollow, settleSteps, showUnseenEnd]);

  const restore = useCallback(async (isCancelled: () => boolean) => {
    const saved = await readSavedRun();
    if (isCancelled() || !saved) return;
    showSavedRun(saved);
    if (saved.shouldResume) followFix();
  }, [readSavedRun, showSavedRun, followFix]);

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
    unfollow();
    try {
      setStatus('creating_worktree');
      setStalled(false);
      resetRun(buildFixStepsFromBackend(1));
      await api.triggerSecurityFix(repoId, Array.from(selectedCves));

      // Subscribe to SSE for live updates — reuse shared handler.
      followFix();
    } catch (error) {
      setStatus('failed');
      setOutput(prev => [...prev, startFailure('start', error)]);
    }
  }, [repoId, selectedCves, unfollow, resetRun, followFix]);

  const resume = useCallback(async () => {
    unfollow();
    try {
      setStatus('creating_worktree');
      setStalled(false);
      setFailedStep(undefined);
      // Keep existing output to show history.
      await api.triggerSecurityFix(repoId, Array.from(selectedCves), { resume: true });
      followFix();
    } catch (error) {
      setStatus('failed');
      setOutput(prev => [...prev, startFailure('resume', error)]);
    }
  }, [repoId, selectedCves, unfollow, followFix]);

  const restart = useCallback(async () => {
    unfollow();
    try {
      setStatus('creating_worktree');
      setStalled(false);
      resetRun(buildFixStepsFromBackend(1));
      await api.triggerSecurityFix(repoId, Array.from(selectedCves), { restart: true });
      followFix();
    } catch (error) {
      setStatus('failed');
      setOutput(prev => [...prev, startFailure('restart', error)]);
    }
  }, [repoId, selectedCves, unfollow, resetRun, followFix]);

  /** A refused clear has discarded nothing: say why, and show the fix that is there. */
  const showRefusedClear = useCallback(async (reason: string, previous: FixStatus) => {
    toast.error(`Fix not cleared: ${reason}`);
    const saved = await readSavedRun();
    if (saved) {
      resetRun([]);
      showSavedRun(saved);
    } else {
      setStatus(previous);
    }
    if (!saved || saved.shouldResume) followFix();
  }, [readSavedRun, resetRun, showSavedRun, followFix]);

  const clear = useCallback(async () => {
    unfollow();
    setStalled(false);
    // Shown at once: the server holds the request while the fix stops.
    setStatus('clearing');
    setRequestingClear(true);
    let outcome: string | undefined;
    try {
      outcome = (await api.clearSecurityFixState(repoId)).status;
    } catch (err) {
      if (err instanceof ApiError && err.status === CONFLICT_STATUS) {
        await showRefusedClear(err.message, status);
        setRequestingClear(false);
        return;
      }
      toast.error('Failed to clear fix state');
    }
    setStatus(outcome === 'clearing' ? 'clearing' : 'idle');
    setRequestingClear(false);
    resetRun([]);
  }, [repoId, status, unfollow, resetRun, showRefusedClear]);

  /** Show what is there once a clear has ended: nothing, or a fix started since. */
  const showAfterClear = useCallback((state: SavedFixState) => {
    const saved = deriveRestoredFixState(state);
    resetRun([]);
    if (!saved) {
      setStatus('idle');
      return;
    }
    showSavedRun(saved);
    if (saved.shouldResume) followFix();
  }, [resetRun, showSavedRun, followFix]);

  // While the request is held, its answer says how the clear went.
  useClearingWatch(repoId, status === 'clearing' && !requestingClear, showAfterClear);

  const cancel = useCallback(async () => {
    unfollow();
    try { await api.cancelSecurityFix(repoId); } catch { /* best effort */ }
    setStatus('idle');
    setSteps([]);
    setOutput([]);
    setFailedStep(undefined);
    setWorktreePath(undefined);
  }, [repoId, unfollow]);

  const retryConnection = useCallback(() => {
    setStalled(false);
    followFix();
  }, [followFix]);

  return {
    status, steps, output, stalled, prURL, failedStep, worktreePath,
    start, resume, restart, cancel, clear, retryConnection, restore,
  };
}
