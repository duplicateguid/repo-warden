import { useState, useEffect, useCallback } from 'react';
import { RotateCcw, AlertTriangle } from 'lucide-react';
import type { Repository } from '../RepoCard';
import type { Severity } from './types';
import { FixButton, FixPanel } from './FixPanel';
import { RebuildToggle, ScanPanel, usableScanResult } from './ScanPanel';
import { SummaryBar } from './SummaryBar';
import { VulnerabilityTable } from './VulnerabilityTable';
import { useSecurityFix } from './useSecurityFix';
import { useSecurityScan } from './useSecurityScan';
import { formatRelativeTime } from '../../lib/relativeTime';

type SecurityTabProps = Readonly<{
  repo: Repository;
}>;

export function SecurityTab({ repo }: SecurityTabProps) {
  const [selectedCves, setSelectedCves] = useState<Set<string>>(() => new Set());
  const [severityFilter, setSeverityFilter] = useState<Severity | null>(null);
  const [sortField, setSortField] = useState('severity');
  const [sortDirection, setSortDirection] = useState<'asc' | 'desc'>('asc');
  const scan = useSecurityScan(repo.id);
  const fix = useSecurityFix(repo.id, selectedCves);

  // On mount: fetch cached results + check status + restore fix state
  const { restore: restoreScan, stopPolling } = scan;
  const { restore: restoreFix } = fix;
  useEffect(() => {
    let cancelled = false;
    const isCancelled = () => cancelled;

    async function init() {
      await restoreScan(isCancelled);
      await restoreFix(isCancelled);
    }

    void init();
    return () => {
      cancelled = true;
      stopPolling();
    };
  }, [restoreScan, restoreFix, stopPolling]);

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

  const result = usableScanResult(scan);
  if (!result) return <ScanPanel scan={scan} hasGolem={repo.hasGolem} />;

  return (
    <div className="flex flex-col h-full">
      {/* Summary bar */}
      <div className="p-4 border-b border-[var(--arc-border)]">
        <SummaryBar summary={result.summary} onSeverityClick={handleSeverityClick} activeSeverity={severityFilter} />

        {/* Error banner if scan had partial errors */}
        {result.error && (
          <div className="mt-2 flex items-center gap-2 bg-[var(--arc-accent-gold)]/10 border border-[var(--arc-accent-gold)]/20 rounded-sm px-3 py-1.5">
            <AlertTriangle className="w-3 h-3 text-[var(--arc-accent-gold)] shrink-0" />
            <span className="text-[10px] text-[var(--arc-text-secondary)]">
              Scan completed with warnings: {result.error}
            </span>
          </div>
        )}

        {/* Metadata + actions row */}
        <div className="flex items-center justify-between mt-3 text-[11px]">
          <span className="text-[var(--arc-text-muted)]">
            Scanned {formatRelativeTime(result.scannedAt)} on branch {result.branch}
            {result.duration && <> ({result.duration})</>}
          </span>
          <div className="flex items-center gap-2">
            <RebuildToggle scan={scan} hasGolem={repo.hasGolem} />
            <button
              onClick={scan.trigger}
              className="flex items-center gap-1 px-2 py-1 rounded-sm text-[10px] font-medium bg-[var(--arc-bg-hover)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-border)] hover:text-[var(--arc-text-primary)] transition-all"
            >
              <RotateCcw className="w-3 h-3" /> Rescan
            </button>
            <FixButton fix={fix} selectedCount={selectedCves.size} />
          </div>
        </div>
      </div>

      {/* Vulnerability table */}
      <div className="flex-1 overflow-auto">
        <VulnerabilityTable
          vulnerabilities={result.vulnerabilities}
          selectedCves={selectedCves}
          onSelectionChange={setSelectedCves}
          severityFilter={severityFilter}
          sortField={sortField}
          sortDirection={sortDirection}
          onSort={handleSort}
        />
      </div>

      <FixPanel fix={fix} />
    </div>
  );
}
