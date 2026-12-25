import { useMemo } from 'react';
import type { ClusterDataCache } from './types';
import {
  HeroBanner,
  Triptych,
  TriptychSkeleton,
  KubectlMissingBanner,
  YourApps,
} from './ClusterWidgets';
import type { GolemCluster, GolemClusterStatus } from '../../api/client';
import { Loader2, Radio } from 'lucide-react';
import { ACCENT_BORDER, BADGE_SKIN } from '../../lib/controls';
import { ContextBadge, DriftNotice, PluginMissingHint } from './ContextStatus';

interface Props {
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

export function ClusterOverview({ cache, onNavigate, clusters, activeCluster, activeClusterData, status, onSwitchCluster, onSwitchContext, running }: Readonly<Props>) {
  const health = cache.health;
  const pluginMissing = status?.state === 'unavailable';

  const todayDeploys = useMemo(() => {
    if (cache.releases.length === 0) return null;
    const today = new Date().toDateString();
    const todayReleases = cache.releases.filter(rel => {
      try { return new Date(rel.updated).toDateString() === today; } catch { return false; }
    });
    return { today: todayReleases.length, failed: todayReleases.filter(rel => rel.status !== 'deployed').length };
  }, [cache.releases]);

  // Sort once per clusters change. Copy before sorting so we never mutate the
  // clusters prop in place (Array.prototype.sort sorts in-place), which would
  // be an unexpected side effect during render.
  const sortedClusters = useMemo(
    () => [...clusters].sort((a, b) => a.name.localeCompare(b.name)),
    [clusters],
  );

  const renderHealthWidgets = () => {
    if (!cache.loaded) {
      return (
        <div>
          <div className="mx-4 mt-3 flex items-center gap-2 text-[var(--arc-text-secondary)]">
            <Loader2 className="w-4 h-4 animate-spin" />
            <span className="text-xs">Connecting to cluster...</span>
          </div>
          <TriptychSkeleton />
        </div>
      );
    }
    if (health && !health.available) {
      return <KubectlMissingBanner message={health.error} />;
    }
    if (health?.available) {
      return (
        <>
          <HeroBanner health={health} onNavigate={onNavigate} />
          <Triptych health={health} deploys={todayDeploys || undefined} />
        </>
      );
    }
    return null;
  };

  return (
    <div className="flex-1 overflow-y-auto">
      {/* Health widgets — show skeletons while loading */}
      {renderHealthWidgets()}

      {/* Active Cluster Details — renders immediately from config */}
      {activeClusterData && (
        <div className="px-4 py-2">
          <div className="text-[10px] uppercase tracking-wider text-[var(--arc-text-secondary)] font-medium mb-2">Active Cluster</div>
          <div className="bg-[var(--arc-bg-surface)] border border-[var(--arc-bg-hover)] rounded-sm p-3 space-y-1.5">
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
          </div>
        </div>
      )}

      {pluginMissing && <PluginMissingHint />}

      {cache.loaded && health?.available && <YourApps charts={cache.charts} />}

      {/* Cluster Switcher — renders immediately from config */}
      {clusters.length > 1 && (
        <div className="px-4 py-2 border-t border-[var(--arc-bg-hover)] mt-2">
          <div className="flex items-center justify-between mb-2">
            <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-secondary)] font-medium">Switch Cluster</span>
          </div>
          <div className="space-y-1">
            {sortedClusters.map(c => (
              <button
                key={c.name}
                onClick={() => onSwitchCluster(c.name)}
                disabled={c.name === activeCluster || running || pluginMissing}
                className={`w-full flex items-center gap-2 px-3 py-1.5 rounded-sm text-left text-[11px] transition-all ${
                  c.name === activeCluster
                    ? `${BADGE_SKIN.blue} border ${ACCENT_BORDER.blue}`
                    : 'bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)] border border-[var(--arc-bg-hover)]'
                } disabled:cursor-default`}
              >
                <Radio className={`w-3 h-3 ${c.name === activeCluster ? 'text-[var(--arc-accent-blue)]' : 'text-[var(--arc-text-secondary)]'}`} />
                <span className="font-medium">{c.name}</span>
                {c.name === activeCluster && <span className="text-[10px] text-[var(--arc-text-secondary)] ml-auto">(active)</span>}
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
