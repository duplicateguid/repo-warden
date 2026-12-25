import type { ClusterDataCache } from './types';
import { Skeleton } from '@loom/ui/skeleton';
import { Loader2 } from 'lucide-react';
import { KubectlMissingBanner, HelmTimeline, StaleDeploys } from './ClusterWidgets';

interface Props {
  cache: ClusterDataCache;
}

export function ClusterDeploys({ cache }: Readonly<Props>) {
  if (!cache.loaded) {
    return (
      <div className="flex-1 overflow-y-auto px-4 py-3 space-y-2">
        <div className="flex items-center gap-2 text-[var(--arc-text-secondary)] mb-2">
          <Loader2 className="w-4 h-4 animate-spin" />
          <span className="text-xs">Loading deploy data...</span>
        </div>
        {[1, 2, 3, 4, 5].map(i => <Skeleton key={i} className="h-14 w-full" />)}
      </div>
    );
  }

  // If health data indicates kubectl is not available, show banner
  if (cache.health && !cache.health.available) {
    return (
      <div className="flex-1 overflow-y-auto">
        <KubectlMissingBanner message={cache.health.error || 'helm not found — install helm for deploy tracking'} />
      </div>
    );
  }

  return (
    <div className="flex-1 overflow-y-auto">
      <StaleDeploys drifts={cache.drifts} />
      <div className="px-4 py-2">
        <div className="text-[10px] uppercase tracking-wider text-[var(--arc-text-secondary)] font-medium mb-2">
          Recent Releases
        </div>
        <HelmTimeline releases={cache.releases} />
      </div>
    </div>
  );
}
