import type { GolemClusterState, GolemClusterStatus } from '../../api/client';
import { accentAction, accentBadge } from '../../lib/controls';

/** Command that provides `gol cluster status` and `gol cluster switch`. */
const INSTALL_PLUGIN_COMMAND = 'gol plugin install cluster';

// States without an entry have nothing to say about the kube context.
const BADGES: Partial<Record<GolemClusterState, { label: string; skin: string }>> = {
  aligned: { label: 'Context aligned', skin: accentBadge('green') },
  drifted: { label: 'Context drifted', skin: accentBadge('orange') },
  unknown: { label: 'Context unknown', skin: 'bg-[var(--arc-bg-hover)] text-[var(--arc-text-secondary)]' },
};

export function ContextBadge({ status }: Readonly<{ status?: GolemClusterStatus }>) {
  const badge = status && BADGES[status.state];
  if (!badge) return null;
  return (
    <span title={status.remedy || undefined} className={`text-[10px] px-1.5 py-0.5 rounded-sm ${badge.skin}`}>
      {badge.label}
    </span>
  );
}

interface DriftNoticeProps {
  status?: GolemClusterStatus;
  running: boolean;
  onSwitchContext: () => void;
}

export function DriftNotice({ status, running, onSwitchContext }: Readonly<DriftNoticeProps>) {
  if (status?.state !== 'drifted') return null;
  return (
    <div className="mt-2 ml-4 space-y-1.5 text-[11px] text-[var(--arc-text-secondary)]">
      <div>Current context: <span className="text-[var(--arc-text-primary)]">{status.currentContext || 'none'}</span></div>
      <div>Expected context: <span className="text-[var(--arc-text-primary)]">{status.expectedContext}</span></div>
      <button type="button" onClick={onSwitchContext} disabled={running} className={accentAction('orange', 'sm')}>
        Switch context
      </button>
    </div>
  );
}

export function PluginMissingHint() {
  return (
    <p className="px-4 py-2 text-[11px] text-[var(--arc-text-secondary)]">
      Cluster switching is unavailable. Run{' '}
      <code className="text-[var(--arc-text-primary)]">{INSTALL_PLUGIN_COMMAND}</code> to enable it.
    </p>
  );
}
