import { useCallback, useRef, useState } from 'react';
import type { ScanResult, ScanStatus } from './types';
import { readRebuildSbomsPreference, shouldPollScanStatus, writeRebuildSbomsPreference } from './securityScan';
import { api } from '../../api/client';
import { useLiveRefresh } from '../../hooks/useLiveRefresh';

const SCAN_POLL_MS = 2000;

export interface SecurityScan {
  result: ScanResult | null;
  status: ScanStatus;
  rebuildSboms: boolean;
  toggleRebuildSboms: () => void;
  trigger: () => Promise<void>;
  cancel: () => void;
  stopPolling: () => void;
  /** Load the cached results, then the status, polling if a scan is running. */
  restore: (isCancelled: () => boolean) => Promise<void>;
}

/** One repository's scan: its results, its progress, and starting a new one. */
export function useSecurityScan(repoId: string): SecurityScan {
  const [result, setResult] = useState<ScanResult | null>(null);
  const [status, setStatus] = useState<ScanStatus>('idle');
  const [rebuildSboms, setRebuildSboms] = useState<boolean>(readRebuildSbomsPreference);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);

  const stopPolling = useCallback(() => {
    if (pollRef.current) {
      clearInterval(pollRef.current);
      pollRef.current = null;
    }
  }, []);

  const fetchResults = useCallback(async () => {
    try {
      const latest = await api.getSecurityResults(repoId);
      if (latest) {
        setResult(latest);
        setStatus(latest.status);
      }
    } catch {
      // no cached results
    }
  }, [repoId]);

  // Live-refresh results when a scan or fix finishes for this repo, even when
  // the scan was triggered in the background (so our own poller never started).
  useLiveRefresh(
    ['security.scan.complete', 'security.fix.complete'],
    () => {
      stopPolling();
      void fetchResults();
    },
    { debounceMs: 300, filter: (n) => !n.repoId || n.repoId === repoId },
  );

  const startPolling = useCallback(() => {
    stopPolling();
    pollRef.current = setInterval(async () => {
      try {
        const { status: latest } = await api.getSecurityStatus(repoId);
        const s = latest as ScanStatus;
        setStatus(s);
        if (s === 'complete' || s === 'failed' || s === 'idle') {
          stopPolling();
          await fetchResults();
        }
      } catch {
        stopPolling();
      }
    }, SCAN_POLL_MS);
  }, [repoId, stopPolling, fetchResults]);

  const restore = useCallback(async (isCancelled: () => boolean) => {
    try {
      const cached = await api.getSecurityResults(repoId);
      if (!isCancelled() && cached) {
        setResult(cached);
        setStatus(cached.status);
      }
    } catch {
      // no cached results
    }

    try {
      const { status: latest } = await api.getSecurityStatus(repoId);
      if (isCancelled()) return;
      const s = latest as ScanStatus;
      setStatus(s);
      if (shouldPollScanStatus(s)) startPolling();
    } catch {
      // status endpoint not available
    }
  }, [repoId, startPolling]);

  const trigger = useCallback(async () => {
    try {
      setResult(null);
      await api.triggerSecurityScan(repoId, { rebuild: rebuildSboms });
      setStatus('building');
      startPolling();
    } catch {
      setStatus('failed');
    }
  }, [repoId, startPolling, rebuildSboms]);

  const cancel = useCallback(() => {
    stopPolling();
    setStatus('idle');
  }, [stopPolling]);

  const toggleRebuildSboms = useCallback(() => {
    setRebuildSboms(prev => {
      const next = !prev;
      writeRebuildSbomsPreference(next);
      return next;
    });
  }, []);

  return { result, status, rebuildSboms, toggleRebuildSboms, trigger, cancel, stopPolling, restore };
}
