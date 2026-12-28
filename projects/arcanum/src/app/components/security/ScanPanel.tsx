import { useState } from 'react';
import { AlertTriangle, ChevronDown, ChevronUp } from 'lucide-react';
import type { ScanResult as SecurityScanResult } from './types';
import { MONO_FONT } from '../../lib/session-output';

function extractErrorSummary(rawOutput: string): string {
  const lines = rawOutput.split('\n');
  const errorLines = lines.filter(l =>
    l.includes('Error:') || l.includes('error:') || l.includes('failed')
  );
  if (errorLines.length > 0) return errorLines.join('\n');
  return rawOutput.slice(-500);
}

export function ErrorDetails({ result }: Readonly<{ result: SecurityScanResult }>) {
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
