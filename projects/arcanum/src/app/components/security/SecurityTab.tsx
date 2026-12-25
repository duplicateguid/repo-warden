import { useState, useEffect, useCallback, useRef } from 'react';
import { Shield, RotateCcw, Sparkles, AlertTriangle, ChevronDown, ChevronUp } from 'lucide-react';
import { toast } from 'sonner';
import type { Repository } from '../RepoCard';
import type { ScanResult as SecurityScanResult, ScanStatus, FixStatus, Severity, FixProgress } from './types';
import { ScanProgress } from './ScanProgress';
import { SummaryBar } from './SummaryBar';
import { VulnerabilityTable } from './VulnerabilityTable';
import { FixWorkflowPanel } from './FixWorkflowPanel';
import { MONO_FONT } from '../../lib/session-output';
import { api } from '../../api/client';
import { useLiveRefresh } from '../../hooks/useLiveRefresh';

type SecurityTabProps = Readonly<{
  repo: Repository;
}>;

export const REBUILD_SBOMS_STORAGE_KEY = 'arc-security-rebuild-sboms';
export const REBUILD_SBOMS_LABEL = 'Rebuild SBOMs';
const REBUILD_SBOMS_COMMAND_HELP =
  'Runs `gol build --skip-validation --generate-sbom` first so grype scans fresh SBOMs. Slower.';

/** Read the persisted "rebuild SBOMs" preference, defaulting to on if unset or if storage is unavailable. */
function readRebuildSbomsPreference(): boolean {
  try {
    const stored = localStorage.getItem(REBUILD_SBOMS_STORAGE_KEY);
    return stored === null ? true : stored === 'true';
  } catch {
    return true;
  }
}

/** Persist the "rebuild SBOMs" preference, tolerating a throwing/unavailable localStorage. */
function writeRebuildSbomsPreference(value: boolean): void {
  try {
    localStorage.setItem(REBUILD_SBOMS_STORAGE_KEY, String(value));
  } catch {
    // best effort — storage may be unavailable (private browsing, quota, etc.)
  }
}

function formatRelativeTime(isoString: string): string {
  const diff = Date.now() - new Date(isoString).getTime();
  const minutes = Math.floor(diff / 60_000);
  if (minutes < 1) return 'just now';
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  return `${days}d ago`;
}

function extractErrorSummary(rawOutput: string): string {
  const lines = rawOutput.split('\n');
  const errorLines = lines.filter(l =>
    l.includes('Error:') || l.includes('error:') || l.includes('failed')
  );
  if (errorLines.length > 0) return errorLines.join('\n');
  return rawOutput.slice(-500);
}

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
  const totalSteps = 6;
  const currentIndex = backendStep - 1;
  return Array.from({ length: totalSteps }, (_, step) => {
    if (step < currentIndex) return { step, status: 'complete', message: '' };
    if (step === currentIndex) return { step, status: 'running', message: '' };
    return { step, status: 'pending', message: '' };
  });
}

export function shouldPollScanStatus(status: ScanStatus): boolean {
  return status === 'building' || status === 'scanning';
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

function ErrorDetails({ result }: Readonly<{ result: SecurityScanResult }>) {
  const [expanded, setExpanded] = useState(false);
  const errorSummary = result.error || extractErrorSummary(result.rawOutput || '');
  const hasRawOutput = (result.rawOutput?.length ?? 0) > 0;

  return (
    <div className="mt-4 w-full max-w-lg">
      {errorSummary && (
        <div className="bg-[var(--arc-accent-red)]/5 border border-[var(--arc-accent-red)]/20 rounded-sm p-3 text-left">
          <div className="flex items-start gap-2">
            <AlertTriangle className="w-3.5 h-3.5 text-[var(--arc-accent-red)] mt-0.5 shrink-0" />
            <p className="text-[11px] text-[var(--arc-text-secondary)] break-all whitespace-pre-wrap" style={{ fontFamily: MONO_FONT }}>
              {errorSummary}
            </p>
          </div>
        </div>
      )}
      {hasRawOutput && (
        <div className="mt-2">
          <button
            onClick={() => setExpanded(e => !e)}
            className="flex items-center gap-1 text-[10px] text-[var(--arc-text-muted)] hover:text-[var(--arc-text-secondary)] transition-colors"
          >
            {expanded ? <ChevronUp className="w-3 h-3" /> : <ChevronDown className="w-3 h-3" />}
            Full output
          </button>
          {expanded && (
            <div className="mt-1 max-h-[200px] overflow-auto bg-[var(--arc-bg-deep)] rounded-sm p-2 border border-[var(--arc-border)]">
              <pre className="text-[10px] text-[var(--arc-text-muted)] whitespace-pre-wrap break-all" style={{ fontFamily: MONO_FONT }}>
                {result.rawOutput}
              </pre>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

export function SecurityTab({ repo }: SecurityTabProps) {
  const [scanResult, setScanResult] = useState<SecurityScanResult | null>(null);
  const [scanStatus, setScanStatus] = useState<ScanStatus>('idle');
  const [fixStatus, setFixStatus] = useState<FixStatus>('idle');
  const [selectedCves, setSelectedCves] = useState<Set<string>>(() => new Set());
  const [severityFilter, setSeverityFilter] = useState<Severity | null>(null);
  const [sortField, setSortField] = useState('severity');
  const [sortDirection, setSortDirection] = useState<'asc' | 'desc'>('asc');
  const [fixOutput, setFixOutput] = useState<string[]>([]);
  const [fixSteps, setFixSteps] = useState<FixProgress[]>([]);
  const [fixStalled, setFixStalled] = useState(false);
  const [prURL, setPrURL] = useState<string | null>(null);
  const [failedStep, setFailedStep] = useState<number | undefined>();
  const [worktreePath, setWorktreePath] = useState<string | undefined>();
  const [rebuildSboms, setRebuildSboms] = useState<boolean>(readRebuildSbomsPreference);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const heartbeatRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  // Build the step pipeline from a backend step number (1-based).
  // Steps below the current one are marked complete, the current one is running.
  const buildStepsFromBackend = useCallback(buildFixStepsFromBackend, []);

  const stopPolling = useCallback(() => {
    if (pollRef.current) {
      clearInterval(pollRef.current);
      pollRef.current = null;
    }
  }, []);

  const fetchResults = useCallback(async () => {
    try {
      const result = await api.getSecurityResults(repo.id);
      if (result) {
        setScanResult(result);
        setScanStatus(result.status);
      }
    } catch {
      // no cached results
    }
  }, [repo.id]);

  // Live-refresh results when a scan or fix finishes for this repo, even when
  // the scan was triggered in the background (so our own poller never started).
  useLiveRefresh(
    ['security.scan.complete', 'security.fix.complete'],
    () => {
      stopPolling();
      void fetchResults();
    },
    { debounceMs: 300, filter: (n) => !n.repoId || n.repoId === repo.id },
  );

  const startPolling = useCallback(() => {
    stopPolling();
    pollRef.current = setInterval(async () => {
      try {
        const { status } = await api.getSecurityStatus(repo.id);
        const s = status as ScanStatus;
        setScanStatus(s);
        if (s === 'complete' || s === 'failed' || s === 'idle') {
          stopPolling();
          await fetchResults();
        }
      } catch {
        stopPolling();
      }
    }, 2000);
  }, [repo.id, stopPolling, fetchResults]);

  // Connect to SSE to resume streaming a running fix.
  const resumeFixSSE = useCallback((repoId: string) => {
    fixAbortRef.current?.();

    const HEARTBEAT_TIMEOUT = 5 * 60_000; // 5 minutes — the agent CLI can be silent for long stretches

    const clearHeartbeat = () => {
      if (heartbeatRef.current) {
        clearTimeout(heartbeatRef.current);
        heartbeatRef.current = null;
      }
    };

    const resetHeartbeat = () => {
      clearHeartbeat();
      heartbeatRef.current = setTimeout(() => {
        setFixStalled(true);
      }, HEARTBEAT_TIMEOUT);
    };

    resetHeartbeat();

    const abort = api.streamSecurityFixStatus(repoId, {
      onStep: (data) => {
        resetHeartbeat();
        setFixStatus(data.status as FixStatus);
        setFixSteps(buildStepsFromBackend(data.step));
        setFailedStep(undefined); // Clear while running.
      },
      onOutput: (line) => {
        resetHeartbeat();
        setFixOutput(prev => [...prev, line]);
      },
      onDone: (data) => {
        clearHeartbeat();
        const finalStatus = data.status === 'done' ? 'done' : 'failed';
        setFixStatus(finalStatus as FixStatus);
        if (data.prURL) setPrURL(data.prURL);
        if (data.error) setFixOutput(prev => [...prev, `Error: ${data.error}`]);
        setFixSteps(prev => {
          const { steps, failedStepNumber } = finalizeSteps(prev, finalStatus);
          if (failedStepNumber !== undefined) {
            setFailedStep(failedStepNumber); // 1-based step number
          }
          return steps;
        });
        fixAbortRef.current = null;
      },
      onError: () => {
        clearHeartbeat();
        // SSE disconnected — the backend fix continues running.
        // Don't mark as failed; the state will be restored on next mount.
        fixAbortRef.current = null;
      },
      onHeartbeat: () => {
        resetHeartbeat();
      },
    });

    fixAbortRef.current = () => {
      clearHeartbeat();
      abort();
    };
  }, [buildStepsFromBackend]);

  // On mount: fetch cached results + check status + restore fix state
  useEffect(() => {
    let cancelled = false;

    const restoreCachedResults = async () => {
      try {
        const result = await api.getSecurityResults(repo.id);
        if (!cancelled && result) {
          setScanResult(result);
          setScanStatus(result.status);
        }
      } catch {
        // no cached results
      }
    };

    const restoreScanStatus = async () => {
      try {
        const { status } = await api.getSecurityStatus(repo.id);
        if (!cancelled) {
          const s = status as ScanStatus;
          setScanStatus(s);
          if (shouldPollScanStatus(s)) startPolling();
        }
      } catch {
        // status endpoint not available
      }
    };

    const restoreFixState = async () => {
      try {
        const fixState = await api.getSecurityFixState(repo.id);
        if (cancelled) return;
        const restored = deriveRestoredFixState(fixState);
        if (!restored) return;
        setFixStatus(restored.status);
        if (restored.output) setFixOutput(restored.output);
        if (restored.prUrl) setPrURL(restored.prUrl);
        if (restored.error) setFixOutput(prev => [...prev, `Error: ${restored.error}`]);
        if (restored.step) setFixSteps(buildStepsFromBackend(restored.step));
        if (restored.worktreePath) setWorktreePath(restored.worktreePath);
        if (restored.failedStep) {
          setFailedStep(restored.failedStep);
          setFixSteps(prev => applyFailedResume(prev, restored.failedStep!));
        }
        if (restored.shouldResume) resumeFixSSE(repo.id);
      } catch {
        // no fix state available
      }
    };

    async function init() {
      await restoreCachedResults();
      await restoreScanStatus();
      await restoreFixState();
    }

    void init();
    return () => {
      cancelled = true;
      stopPolling();
    };
  }, [repo.id, startPolling, stopPolling, resumeFixSSE]);

  const triggerScan = useCallback(async () => {
    try {
      setScanResult(null);
      await api.triggerSecurityScan(repo.id, { rebuild: rebuildSboms });
      setScanStatus('building');
      startPolling();
    } catch {
      setScanStatus('failed');
    }
  }, [repo.id, startPolling, rebuildSboms]);

  const cancelScan = useCallback(() => {
    stopPolling();
    setScanStatus('idle');
  }, [stopPolling]);

  const fixAbortRef = useRef<(() => void) | null>(null);

  // Cleanup SSE on unmount.
  useEffect(() => {
    return () => {
      fixAbortRef.current?.();
      if (heartbeatRef.current) clearTimeout(heartbeatRef.current);
    };
  }, []);

  const triggerFix = useCallback(async () => {
    if (selectedCves.size === 0) return;
    try {
      setFixStatus('creating_worktree');
      setFixOutput([]);
      setFixSteps(buildStepsFromBackend(1));
      setFixStalled(false);
      setPrURL(null);
      setFailedStep(undefined);
      setWorktreePath(undefined);
      await api.triggerSecurityFix(repo.id, Array.from(selectedCves));

      // Subscribe to SSE for live updates — reuse shared handler.
      resumeFixSSE(repo.id);
    } catch {
      setFixStatus('failed');
      setFixOutput(prev => [...prev, 'Failed to start fix workflow']);
    }
  }, [repo.id, selectedCves, buildStepsFromBackend, resumeFixSSE]);

  const resumeFix = useCallback(async () => {
    try {
      setFixStatus('creating_worktree');
      setFixStalled(false);
      setFailedStep(undefined);
      // Keep existing output to show history.
      await api.triggerSecurityFix(repo.id, Array.from(selectedCves), { resume: true });
      resumeFixSSE(repo.id);
    } catch {
      setFixStatus('failed');
      setFixOutput(prev => [...prev, 'Failed to resume fix workflow']);
    }
  }, [repo.id, selectedCves, resumeFixSSE]);

  const restartFix = useCallback(async () => {
    try {
      setFixStatus('creating_worktree');
      setFixOutput([]);
      setFixSteps(buildStepsFromBackend(1));
      setFixStalled(false);
      setPrURL(null);
      setFailedStep(undefined);
      setWorktreePath(undefined);
      await api.triggerSecurityFix(repo.id, Array.from(selectedCves), { restart: true });
      resumeFixSSE(repo.id);
    } catch {
      setFixStatus('failed');
      setFixOutput(prev => [...prev, 'Failed to restart fix workflow']);
    }
  }, [repo.id, selectedCves, buildStepsFromBackend, resumeFixSSE]);

  const handleSort = useCallback((field: string) => {
    setSortField(prev => {
      if (prev === field) {
        setSortDirection(d => d === 'asc' ? 'desc' : 'asc');
        return field;
      }
      setSortDirection('asc');
      return field;
    });
  }, []);

  const handleSeverityClick = useCallback((severity: Severity) => {
    setSeverityFilter(prev => prev === severity ? null : severity);
  }, []);

  const handleRebuildToggle = useCallback(() => {
    setRebuildSboms(prev => {
      const next = !prev;
      writeRebuildSbomsPreference(next);
      return next;
    });
  }, []);

  const rebuildToggle = repo.hasGolem ? (
    <label
      title={REBUILD_SBOMS_COMMAND_HELP}
      className="flex items-center gap-1 px-2 py-1 rounded-sm text-[10px] font-medium text-[var(--arc-text-secondary)] cursor-pointer select-none"
    >
      <input
        type="checkbox"
        checked={rebuildSboms}
        onChange={handleRebuildToggle}
        className="accent-[var(--arc-accent-cyan)]"
      />
      {REBUILD_SBOMS_LABEL}
    </label>
  ) : null;

  const scanDisabled = scanStatus === 'building' || scanStatus === 'scanning';
  const isFailed = scanResult?.status === 'failed' || scanStatus === 'failed';
  const hasVulnerabilities = (scanResult?.vulnerabilities?.length ?? 0) > 0;

  // State A: No scan results and not scanning
  if (!scanResult && !scanDisabled) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center gap-4 p-8">
        <Shield className="w-12 h-12 text-[var(--arc-text-muted)]" />
        <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">No Security Scan Available</h3>
        <p className="text-xs text-[var(--arc-text-secondary)] text-center max-w-sm">
          Run a security scan to check for vulnerabilities in this repository&apos;s dependencies.
        </p>
        <button
          onClick={triggerScan}
          className="px-3 py-1.5 rounded-sm text-xs font-medium bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] hover:bg-[var(--arc-accent-cyan)]/25 border border-[var(--arc-accent-cyan)]/30 transition-all"
        >
          Run Security Scan
        </button>
        {rebuildToggle}
      </div>
    );
  }

  // State B: Scanning in progress
  if (scanDisabled) {
    return (
      <div className="flex-1 flex flex-col p-4">
        <ScanProgress status={scanStatus} onCancel={cancelScan} />
      </div>
    );
  }

  // State C: Scan failed — show error with details
  if (isFailed && !hasVulnerabilities) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center gap-4 p-8">
        <Shield className="w-12 h-12 text-[var(--arc-accent-red)]" />
        <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">Security Scan Failed</h3>
        <p className="text-xs text-[var(--arc-text-secondary)] text-center max-w-sm">
          The scan could not complete.
          {scanResult?.duration && <> Ran for {scanResult.duration}.</>}
          {scanResult?.scannedAt && <> Last attempt {formatRelativeTime(scanResult.scannedAt)}.</>}
        </p>
        {scanResult && <ErrorDetails result={scanResult} />}
        <button
          onClick={triggerScan}
          className="px-3 py-1.5 rounded-sm text-xs font-medium bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] hover:bg-[var(--arc-accent-cyan)]/25 border border-[var(--arc-accent-cyan)]/30 transition-all"
        >
          Retry Scan
        </button>
        {rebuildToggle}
      </div>
    );
  }

  // State D: Results available (with or without vulnerabilities)
  if (scanResult?.summary) {
    return (
      <div className="flex flex-col h-full">
        {/* Summary bar */}
        <div className="p-4 border-b border-[var(--arc-border)]">
          <SummaryBar summary={scanResult.summary} onSeverityClick={handleSeverityClick} activeSeverity={severityFilter} />

          {/* Error banner if scan had partial errors */}
          {scanResult.error && (
            <div className="mt-2 flex items-center gap-2 bg-[var(--arc-accent-gold)]/10 border border-[var(--arc-accent-gold)]/20 rounded-sm px-3 py-1.5">
              <AlertTriangle className="w-3 h-3 text-[var(--arc-accent-gold)] shrink-0" />
              <span className="text-[10px] text-[var(--arc-text-secondary)]">
                Scan completed with warnings: {scanResult.error}
              </span>
            </div>
          )}

          {/* Metadata + actions row */}
          <div className="flex items-center justify-between mt-3 text-[11px]">
            <span className="text-[var(--arc-text-muted)]">
              Scanned {formatRelativeTime(scanResult.scannedAt)} on branch {scanResult.branch}
              {scanResult.duration && <> ({scanResult.duration})</>}
            </span>
            <div className="flex items-center gap-2">
              {rebuildToggle}
              <button
                onClick={triggerScan}
                disabled={scanDisabled}
                className="flex items-center gap-1 px-2 py-1 rounded-sm text-[10px] font-medium bg-[var(--arc-bg-hover)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-border)] hover:text-[var(--arc-text-primary)] disabled:opacity-40 transition-all"
              >
                <RotateCcw className="w-3 h-3" /> Rescan
              </button>
              {selectedCves.size > 0 && (
                <button
                  onClick={triggerFix}
                  disabled={fixStatus !== 'idle' && fixStatus !== 'failed' && fixStatus !== 'done'}
                  className="flex items-center gap-1 px-2 py-1 rounded-sm text-[10px] font-medium bg-[var(--arc-accent-purple)]/15 text-[var(--arc-accent-purple)] hover:bg-[var(--arc-accent-purple)]/25 border border-[var(--arc-accent-purple)]/30 disabled:opacity-40 transition-all"
                >
                  <Sparkles className="w-3 h-3" /> {fixStatus === 'failed' ? 'Retry' : 'Fix'} {selectedCves.size} CVE{selectedCves.size > 1 ? 's' : ''}
                </button>
              )}
            </div>
          </div>
        </div>

        {/* Vulnerability table */}
        <div className="flex-1 overflow-auto">
          <VulnerabilityTable
            vulnerabilities={scanResult.vulnerabilities}
            selectedCves={selectedCves}
            onSelectionChange={setSelectedCves}
            severityFilter={severityFilter}
            sortField={sortField}
            sortDirection={sortDirection}
            onSort={handleSort}
          />
        </div>

        {/* Fix workflow panel */}
        {fixStatus !== 'idle' && (
          <FixWorkflowPanel
            status={fixStatus}
            steps={fixSteps}
            output={fixOutput}
            prURL={prURL}
            stalled={fixStalled}
            failedStep={failedStep}
            worktreePath={worktreePath}
            onRetryConnection={() => {
              setFixStalled(false);
              resumeFixSSE(repo.id);
            }}
            onClearStaleState={async () => {
              fixAbortRef.current?.();
              fixAbortRef.current = null;
              try {
                await api.clearSecurityFixState(repo.id);
              } catch {
                toast.error('Failed to clear fix state');
              }
              setFixStalled(false);
              setFixStatus('idle');
              setFixSteps([]);
              setFixOutput([]);
              setPrURL(null);
              setFailedStep(undefined);
              setWorktreePath(undefined);
            }}
            onCancel={async () => {
              fixAbortRef.current?.();
              fixAbortRef.current = null;
              try { await api.cancelSecurityFix(repo.id); } catch { /* best effort */ }
              setFixStatus('idle');
              setFixSteps([]);
              setFixOutput([]);
              setFailedStep(undefined);
              setWorktreePath(undefined);
            }}
            onResume={resumeFix}
            onRestart={restartFix}
          />
        )}
      </div>
    );
  }

  // Fallback: result exists but missing summary — show error
  return (
    <div className="flex-1 flex flex-col items-center justify-center gap-4 p-8">
      <Shield className="w-12 h-12 text-[var(--arc-accent-red)]" />
      <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">Scan Failed</h3>
      <p className="text-xs text-[var(--arc-text-secondary)] text-center max-w-sm">
        The last security scan did not produce usable results.
      </p>
      {scanResult && <ErrorDetails result={scanResult} />}
      <button
        onClick={triggerScan}
        className="px-3 py-1.5 rounded-sm text-xs font-medium bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] hover:bg-[var(--arc-accent-cyan)]/25 border border-[var(--arc-accent-cyan)]/30 transition-all"
      >
        Retry Scan
      </button>
      {rebuildToggle}
    </div>
  );
}
