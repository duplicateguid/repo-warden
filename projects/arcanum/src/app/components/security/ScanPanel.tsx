import { useState, type ReactNode } from 'react';
import { AlertTriangle, ChevronDown, ChevronUp, Shield } from 'lucide-react';
import type { ScanResult as SecurityScanResult } from './types';
import { ScanProgress } from './ScanProgress';
import { REBUILD_SBOMS_COMMAND_HELP, REBUILD_SBOMS_LABEL, shouldPollScanStatus } from './securityScan';
import type { SecurityScan } from './useSecurityScan';
import { formatRelativeTime } from '../../lib/relativeTime';
import { MONO_FONT } from '../../lib/session-output';

function extractErrorSummary(rawOutput: string): string {
  const lines = rawOutput.split('\n');
  const errorLines = lines.filter(l =>
    l.includes('Error:') || l.includes('error:') || l.includes('failed')
  );
  if (errorLines.length > 0) return errorLines.join('\n');
  return rawOutput.slice(-500);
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

type ScanPanelProps = Readonly<{ scan: SecurityScan; hasGolem: boolean }>;

/** Chooses whether a scan builds fresh SBOMs first; golem repositories only. */
export function RebuildToggle({ scan, hasGolem }: ScanPanelProps) {
  if (!hasGolem) return null;
  return (
    <label
      title={REBUILD_SBOMS_COMMAND_HELP}
      className="flex items-center gap-1 px-2 py-1 rounded-sm text-[10px] font-medium text-[var(--arc-text-secondary)] cursor-pointer select-none"
    >
      <input
        type="checkbox"
        checked={scan.rebuildSboms}
        onChange={scan.toggleRebuildSboms}
        className="accent-[var(--arc-accent-cyan)]"
      />
      {REBUILD_SBOMS_LABEL}
    </label>
  );
}

/** True when a scan failed without finding anything, so there is nothing to list. */
function failedEmpty({ result, status }: SecurityScan): boolean {
  const failed = result?.status === 'failed' || status === 'failed';
  return failed && (result?.vulnerabilities?.length ?? 0) === 0;
}

/** The results to list, or null while there are none and `ScanPanel` takes over. */
export function usableScanResult(scan: SecurityScan): SecurityScanResult | null {
  if (shouldPollScanStatus(scan.status) || failedEmpty(scan)) return null;
  return scan.result?.summary ? scan.result : null;
}

type ScanMessageProps = ScanPanelProps & Readonly<{
  title: string;
  failed?: boolean;
  action: string;
  children: ReactNode;
}>;

/** A centred message with a button that starts a scan. */
function ScanMessage({ scan, hasGolem, title, failed = false, action, children }: ScanMessageProps) {
  return (
    <div className="flex-1 flex flex-col items-center justify-center gap-4 p-8">
      <Shield className={`w-12 h-12 ${failed ? 'text-[var(--arc-accent-red)]' : 'text-[var(--arc-text-muted)]'}`} />
      <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">{title}</h3>
      <p className="text-xs text-[var(--arc-text-secondary)] text-center max-w-sm">{children}</p>
      {failed && scan.result && <ErrorDetails result={scan.result} />}
      <button
        onClick={scan.trigger}
        className="px-3 py-1.5 rounded-sm text-xs font-medium bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] hover:bg-[var(--arc-accent-cyan)]/25 border border-[var(--arc-accent-cyan)]/30 transition-all"
      >
        {action}
      </button>
      <RebuildToggle scan={scan} hasGolem={hasGolem} />
    </div>
  );
}

/** What the tab shows without usable results: no scan yet, a running one or a failed one. */
export function ScanPanel({ scan, hasGolem }: ScanPanelProps) {
  const { result, status } = scan;

  if (shouldPollScanStatus(status)) {
    return (
      <div className="flex-1 flex flex-col p-4">
        <ScanProgress status={status} onCancel={scan.cancel} />
      </div>
    );
  }

  if (!result) {
    return (
      <ScanMessage scan={scan} hasGolem={hasGolem} title="No Security Scan Available" action="Run Security Scan">
        Run a security scan to check for vulnerabilities in this repository&apos;s dependencies.
      </ScanMessage>
    );
  }

  if (failedEmpty(scan)) {
    return (
      <ScanMessage scan={scan} hasGolem={hasGolem} title="Security Scan Failed" failed action="Retry Scan">
        The scan could not complete.
        {result.duration && <> Ran for {result.duration}.</>}
        {result.scannedAt && <> Last attempt {formatRelativeTime(result.scannedAt)}.</>}
      </ScanMessage>
    );
  }

  // A result exists but has no summary.
  return (
    <ScanMessage scan={scan} hasGolem={hasGolem} title="Scan Failed" failed action="Retry Scan">
      The last security scan did not produce usable results.
    </ScanMessage>
  );
}
