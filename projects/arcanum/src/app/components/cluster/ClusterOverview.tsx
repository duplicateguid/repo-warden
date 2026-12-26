import type { ClusterDataCache } from './types';
import { YourApps } from './ClusterWidgets';
import type { GolemCluster, GolemClusterStatus } from '../../api/client';
import { Surface } from '../../skins/primitives/Surface';
import { ContextBadge, DriftNotice, PluginMissingHint } from './ContextStatus';
import { ClusterSwitcher, HealthSummary } from './overviewParts';

export interface ClusterOverviewProps {
  cache: ClusterDataCache;
  onNavigate: (tab: string) => void;
  clusters: GolemCluster[];
  activeCluster: string;
  activeClusterData?: GolemCluster;
  status?: GolemClusterStatus;
  onSwitchCluster: (name: string) => void;
  onSwitchContext: () => void;
  running: boolean;
}

export function ClusterOverview({ cache, onNavigate, clusters, activeCluster, activeClusterData, status, onSwitchCluster, onSwitchContext, running }: Readonly<ClusterOverviewProps>) {
  const health = cache.health;
  const pluginMissing = status?.state === 'unavailable';

  return (
    <div className="flex-1 overflow-y-auto">
      {/* Health widgets — show skeletons while loading */}
      <HealthSummary cache={cache} onNavigate={onNavigate} />

      {/* Active Cluster Details — renders immediately from config */}
      {activeClusterData && (
        <div className="px-4 py-2">
          <div className="text-[10px] uppercase tracking-wider text-[var(--arc-text-secondary)] font-medium mb-2">Active Cluster</div>
          <Surface as="div" className="bg-[var(--arc-bg-surface)] border border-[var(--arc-bg-hover)] rounded-sm p-3 space-y-1.5">
            <div className="flex items-center gap-2">
              <div className="w-2 h-2 rounded-full bg-[var(--arc-accent-green)]" />
              <span className="text-[var(--arc-text-primary)] font-semibold text-sm">{activeClusterData.name}</span>
              <ContextBadge status={status} />
            </div>
            <div className="text-[11px] text-[var(--arc-text-secondary)] space-y-1 ml-4">
              {activeClusterData.kubeContext && <div><span className="text-[var(--arc-text-secondary)]">Context:</span> <span className="text-[var(--arc-text-primary)]">{activeClusterData.kubeContext}</span></div>}
              {activeClusterData.registries?.length > 0 && (
                <div><span className="text-[var(--arc-text-secondary)]">Registries:</span> <span className="text-[var(--arc-text-primary)]">{activeClusterData.registries.join(', ')}</span></div>
              )}
            </div>
            <DriftNotice status={status} running={running} onSwitchContext={onSwitchContext} />
          </Surface>
        </div>
      )}

      {pluginMissing && <PluginMissingHint />}

      {cache.loaded && health?.available && <YourApps charts={cache.charts} />}

      {/* Cluster Switcher — renders immediately from config */}
      <ClusterSwitcher
        clusters={clusters}
        activeCluster={activeCluster}
        disabled={running || pluginMissing}
        onSwitchCluster={onSwitchCluster}
      />
    </div>
  );
}
