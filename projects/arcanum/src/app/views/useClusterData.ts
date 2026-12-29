import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '../api/client';
import { EMPTY_CACHE, type ClusterDataCache, type ClusterHealthResponse } from '../components/cluster/types';
import { useVisibleInterval } from '../hooks/useVisibleInterval';

const HEALTH_UNREAD: ClusterHealthResponse = {
  available: false,
  error: 'Failed to fetch',
  nodes: { total: 0, ready: 0 },
  pods: { running: 0, pending: 0, failed: 0, total: 0 },
};

/** One request, and the part of the data that it fills. */
interface ClusterRead {
  name: string;
  read: () => Promise<Partial<ClusterDataCache>>;
}

const readHealth = async (): Promise<Partial<ClusterDataCache>> => {
  // The panes have a banner for this one, so it is not reported as a failed read.
  try {
    return { health: await api.getClusterHealth() };
  } catch {
    return { health: HEALTH_UNREAD };
  }
};

const READS: ClusterRead[] = [
  { name: 'cluster health', read: readHealth },
  { name: 'applications', read: async () => ({ charts: (await api.getClusterCharts()).charts || [] }) },
  { name: 'releases', read: async () => ({ releases: (await api.getClusterHelmReleases()).releases || [] }) },
  {
    name: 'stale deployments',
    read: async () => {
      const drift = await api.getClusterDeployDrift();
      return { drifts: drift.available ? (drift.drifts || []) : [] };
    },
  },
  { name: 'problem pods', read: async () => ({ problemPods: (await api.getClusterPodProblems()).pods || [] }) },
  { name: 'node resources', read: async () => ({ nodeResources: (await api.getClusterNodeResources()).nodes || [] }) },
  { name: 'warning events', read: async () => ({ events: (await api.getClusterEvents()).events || [] }) },
];

/** Runs every read. One that fails keeps the others, and what was there before it. */
async function readCluster(): Promise<{ read: Partial<ClusterDataCache>; failed: string[] }> {
  const results = await Promise.allSettled(READS.map(({ read }) => read()));
  const read: Partial<ClusterDataCache> = {};
  const failed: string[] = [];
  results.forEach((result, i) => {
    if (result.status === 'fulfilled') Object.assign(read, result.value);
    else failed.push(READS[i].name);
  });
  return { read, failed };
}

/**
 * The cluster's data, read at once and then every `pollSeconds` while the app is
 * visible; 0 turns polling off. `failedReads` names what the last read did not get.
 */
export function useClusterData(pollSeconds: number) {
  const [cache, setCache] = useState<ClusterDataCache>(EMPTY_CACHE);
  const [failedReads, setFailedReads] = useState<string[]>([]);
  const lastRead = useRef({ id: 0, startedAt: 0 });

  const refresh = useCallback(async () => {
    const id = lastRead.current.id + 1;
    lastRead.current = { id, startedAt: Date.now() };
    const { read, failed } = await readCluster();
    // Only the newest read may publish, so a slow one cannot undo a later one.
    if (id !== lastRead.current.id) return;
    setCache((prev) => ({ ...prev, ...read, loaded: true }));
    setFailedReads(failed);
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const pollMs = pollSeconds * 1000;
  // The interval also ticks whenever the window gets focus. A read is seven requests,
  // most of which start kubectl or helm, so one that is still recent is left to stand.
  const poll = useCallback(() => {
    if (Date.now() - lastRead.current.startedAt >= pollMs / 2) void refresh();
  }, [pollMs, refresh]);
  useVisibleInterval(poll, pollMs);

  return { cache, failedReads };
}
