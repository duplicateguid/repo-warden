import { useState } from 'react';
import { AlertTriangle, ChevronLeft, ChevronRight, Lock, X, type LucideIcon } from 'lucide-react';
import { toast } from 'sonner';
import { BLOCKED_LABEL } from '../lib/syncBlock';

export interface SyncFailure {
  name: string;
  detail: string;
}

// Pageable toast shown after Sync All for the repositories that failed, and another for the blocked ones.
function SyncFailureToast({ title, icon: Icon, failures, toastId }: Readonly<{ title: string; icon: LucideIcon; failures: SyncFailure[]; toastId: string | number }>) {
  const [page, setPage] = useState(0);
  const f = failures[page];
  return (
    <div className="flex flex-col gap-1.5 w-[320px]">
      <div className="flex items-center gap-2 text-[var(--arc-accent-red)]">
        <Icon className="w-4 h-4 shrink-0" />
        <span className="font-semibold text-sm">{title} ({failures.length})</span>
      </div>
      <div className="text-xs text-[var(--arc-text-primary)] overflow-hidden">
        <span className="font-medium">{f.name}</span>
        <p className="text-[var(--arc-text-muted)] mt-0.5 truncate" title={f.detail}>{f.detail}</p>
      </div>
      <div className="flex items-center justify-between pt-1 border-t border-[var(--arc-border)]/50">
        {failures.length > 1 ? (
          <span className="text-[10px] text-[var(--arc-text-muted)]">{page + 1} of {failures.length}</span>
        ) : <span />}
        <div className="flex gap-1">
          {failures.length > 1 && (
            <>
              <button onClick={() => setPage(p => Math.max(0, p - 1))} disabled={page === 0}
                className="p-0.5 rounded hover:bg-[var(--arc-border)] disabled:opacity-30 text-[var(--arc-text-primary)]">
                <ChevronLeft className="w-3.5 h-3.5" />
              </button>
              <button onClick={() => setPage(p => Math.min(failures.length - 1, p + 1))} disabled={page === failures.length - 1}
                className="p-0.5 rounded hover:bg-[var(--arc-border)] disabled:opacity-30 text-[var(--arc-text-primary)]">
                <ChevronRight className="w-3.5 h-3.5" />
              </button>
            </>
          )}
          <button onClick={() => toast.dismiss(toastId)}
            className="p-0.5 rounded hover:bg-[var(--arc-border)] text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)] ml-1">
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>
    </div>
  );
}

function showList(idPrefix: string, title: string, icon: LucideIcon, failures: SyncFailure[]) {
  const id = `${idPrefix}-${Date.now()}`;
  toast.custom(
    () => (
      <div className="bg-[var(--arc-bg-deep)] border border-[var(--arc-accent-red)]/40 rounded-lg px-4 py-3 shadow-xl shadow-[var(--arc-accent-red)]/10">
        <SyncFailureToast title={title} icon={icon} failures={failures} toastId={id} />
      </div>
    ),
    { id, duration: Infinity, position: 'bottom-right' }
  );
}

export function showSyncFailures(failures: SyncFailure[]) {
  showList('sync-failures', 'Sync Failures', AlertTriangle, failures);
}

/** Lists the repositories that Sync All could not sync because of files in their working tree. */
export function showSyncBlocked(blocked: SyncFailure[]) {
  showList('sync-blocked', BLOCKED_LABEL, Lock, blocked);
}
