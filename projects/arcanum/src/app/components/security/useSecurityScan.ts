import { useCallback, useEffect, useRef, useState } from 'react';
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
  /** Load the cached results, then the status, polling if a scan is running. */
  restore: (isCancelled: () => boolean) => Promise<void>;
}

/** One repository's scan: its results, its progress, and starting a new one. */
export function useSecurityScan(repoId: string): SecurityScan {
  const [result, setResult] = useState<ScanResult | null>(null);
  const [status, setStatus] = useState<ScanStatus>('idle');
  const [rebuildSboms, setRebuildSboms] = useState<boolean>(readRebuildSbomsPreference);
  /** Stops the current polling; null while nothing is polled. */
  const pollRef = useRef<(() => void) | null>(null);
  const mountedRef = useRef(false);

  const stopPolling = useCallback(() => {
    pollRef.current?.();
    pollRef.current = null;
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      stopPolling();
    };
  }, [stopPolling]);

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

  /** The scan's status, or null when it cannot be read just now. */
  const readStatus = useCallback(async (): Promise<ScanStatus | null> => {
    try {
      const { status: latest } = await api.getSecurityStatus(repoId);
      return latest as ScanStatus;
    } catch {
      return null;
    }
  }, [repoId]);

  // Polls until the scan ends. A failed poll says nothing about the scan, so
  // the next one follows all the same.
  const startPolling = useCallback(() => {
    stopPolling();
    // A request that was under way when the tab closed must not start this.
    if (!mountedRef.current) return;

    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      const latest = await readStatus();
      if (stopped) return;
      if (latest) setStatus(latest);
      if (latest && !shouldPollScanStatus(latest)) {
        stopPolling();
        await fetchResults();
        return;
      }
      timer = setTimeout(poll, SCAN_POLL_MS);
    };
    timer = setTimeout(poll, SCAN_POLL_MS);
    pollRef.current = () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [readStatus, stopPolling, fetchResults]);

  // The scan may have started, ended or gone on while events were being missed.
  const resync = useCallback(async () => {
    const pollBefore = pollRef.current;
    const latest = await readStatus();
    // If polling started or stopped meanwhile, this status is out of date.
    if (!latest || pollRef.current !== pollBefore) return;
    setStatus(latest);
    if (shouldPollScanStatus(latest)) {
      startPolling();
      return;
    }
    stopPolling();
    await fetchResults();
  }, [readStatus, startPolling, stopPolling, fetchResults]);

  // Live-refresh results when a scan or fix finishes for this repo, even when
  // the scan was triggered in the background (so our own poller never started).
  useLiveRefresh(
    ['security.scan.complete', 'security.scan.failed', 'security.fix.complete'],
    (notification) => {
      if (!notification) {
        void resync();
        return;
      }
      stopPolling();
      void fetchResults();
    },
    { debounceMs: 300, filter: (n) => !n.repoId || n.repoId === repoId },
  );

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

    const latest = await readStatus();
    if (isCancelled() || !latest) return;
    setStatus(latest);
    if (shouldPollScanStatus(latest)) startPolling();
  }, [repoId, readStatus, startPolling]);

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

  return { result, status, rebuildSboms, toggleRebuildSboms, trigger, cancel, restore };
}
