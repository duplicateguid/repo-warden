/** The parts of the cluster overview that every skin's presenter shows. */
import { useMemo } from 'react';
import { Loader2, Radio } from 'lucide-react';
import type { GolemCluster } from '../../api/client';
import { ACCENT_BORDER, BADGE_SKIN } from '../../lib/controls';
import { HeroBanner, KubectlMissingBanner, Triptych, TriptychSkeleton } from './ClusterWidgets';
import type { ClusterDataCache, HelmRelease } from './types';

/** Releases updated today, and how many of those are not deployed. */
function countTodayDeploys(releases: readonly HelmRelease[]) {
  if (releases.length === 0) return undefined;
  const today = new Date().toDateString();
  const todayReleases = releases.filter((rel) => {
    try { return new Date(rel.updated).toDateString() === today; } catch { return false; }
  });
  return { today: todayReleases.length, failed: todayReleases.filter((rel) => rel.status !== 'deployed').length };
}

/** The health banner and counts, their skeleton while loading, or why there are none. */
export function HealthSummary({ cache, onNavigate }: Readonly<{ cache: ClusterDataCache; onNavigate: (tab: string) => void }>) {
  const deploys = useMemo(() => countTodayDeploys(cache.releases), [cache.releases]);
  const health = cache.health;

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
  if (!health) return null;
  if (!health.available) return <KubectlMissingBanner message={health.error} />;
  return (
    <>
      <HeroBanner health={health} onNavigate={onNavigate} />
      <Triptych health={health} deploys={deploys} />
    </>
  );
}

interface ClusterSwitcherProps {
  clusters: GolemCluster[];
  activeCluster: string;
  disabled: boolean;
  onSwitchCluster: (name: string) => void;
}

/** A button per cluster; nothing when there is only one. */
export function ClusterSwitcher({ clusters, activeCluster, disabled, onSwitchCluster }: Readonly<ClusterSwitcherProps>) {
  // Copy before sorting: sort() works in place and `clusters` is a prop.
  const sorted = useMemo(() => [...clusters].sort((a, b) => a.name.localeCompare(b.name)), [clusters]);
  if (clusters.length < 2) return null;

  return (
    <div className="px-4 py-2 border-t border-[var(--arc-bg-hover)] mt-2">
      <div className="flex items-center justify-between mb-2">
        <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-secondary)] font-medium">Switch Cluster</span>
      </div>
      <div className="space-y-1">
        {sorted.map((c) => {
          const active = c.name === activeCluster;
          return (
            <button
              key={c.name}
              onClick={() => onSwitchCluster(c.name)}
              disabled={active || disabled}
              className={`w-full flex items-center gap-2 px-3 py-1.5 rounded-sm text-left text-[11px] transition-all ${
                active
                  ? `${BADGE_SKIN.blue} border ${ACCENT_BORDER.blue}`
                  : 'bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)] border border-[var(--arc-bg-hover)]'
              } disabled:cursor-default`}
            >
              <Radio className={`w-3 h-3 ${active ? 'text-[var(--arc-accent-blue)]' : 'text-[var(--arc-text-secondary)]'}`} />
              <span className="font-medium">{c.name}</span>
              {active && <span className="text-[10px] text-[var(--arc-text-secondary)] ml-auto">(active)</span>}
            </button>
          );
        })}
      </div>
    </div>
  );
}
