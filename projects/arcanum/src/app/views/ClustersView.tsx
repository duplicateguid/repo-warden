import { useState, useRef, useEffect, useCallback, useMemo, type RefObject } from 'react';
import { Loader2, LayoutDashboard, Rocket, HeartPulse, Terminal } from 'lucide-react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import { api, type GolemCluster, type GolemClusterStatus } from '../api/client';
import { SessionOutputPane } from '../components/SessionOutputPane';
import { type OutputLine } from '../lib/session-output';
import { streamCommand, buildStreamCallbacks, nowTimestamp } from '../lib/command-stream';
import { refreshJobs } from '../components/jobs/jobStore';
import type { ClusterSubTab, ClusterDataCache } from '../components/cluster/types';
import { ClusterDeploys } from '../components/cluster/ClusterDeploys';
import { ClusterHealth } from '../components/cluster/ClusterHealth';
import type { SecondaryNavItem } from '../shell/SecondaryRail';
import { ShellRail } from '../shell/skinnedNav';
import { useTopbar } from '../shell/ShellContext';
import { SkinSlot } from '../skins/SkinSlot';
import { useClusterData } from './useClusterData';
import { UNKNOWN_CAUSE, errorMessage } from '../lib/errorMessage';

const SUBTABS: SecondaryNavItem[] = [
  { id: 'overview', label: 'Overview', icon: LayoutDashboard },
  { id: 'deploys', label: 'Deploys', icon: Rocket },
  { id: 'health', label: 'Health', icon: HeartPulse },
  { id: 'output', label: 'Output', icon: Terminal },
];

interface ClusterPanesProps {
  clustersLoading: boolean;
  error: string;
  cache: ClusterDataCache;
  clusters: GolemCluster[];
  activeCluster: string;
  activeClusterData?: GolemCluster;
  onNavigate: (tab: string) => void;
  status?: GolemClusterStatus;
  onSwitchCluster: (name: string) => void;
  onSwitchContext: () => void;
  running: boolean;
  output: OutputLine[];
  outputRef: RefObject<HTMLDivElement | null>;
}

function PaneSpinner() {
  return (
    <div className="flex items-center justify-center py-12 text-[var(--arc-text-secondary)]">
      <Loader2 className="w-5 h-5 animate-spin" />
    </div>
  );
}

/** Names what the last read did not get, so that an old or empty list is not taken for the current one. */
function FailedReads({ names }: Readonly<{ names: string[] }>) {
  if (names.length === 0) return null;
  return (
    <output className="block px-4 py-2 text-xs text-[var(--arc-accent-gold)]">
      Could not read {names.join(', ')}. What is shown for them may be missing or out of date.
    </output>
  );
}

function ClusterPanes({
  clustersLoading,
  error,
  cache,
  clusters,
  activeCluster,
  activeClusterData,
  onNavigate,
  status,
  onSwitchCluster,
  onSwitchContext,
  running,
  output,
  outputRef,
}: Readonly<ClusterPanesProps>) {
  if (clustersLoading) {
    return <PaneSpinner />;
  }

  if (error && !cache.loaded) {
    return <div className="p-4 text-center text-[var(--arc-accent-red)] text-sm">{error}</div>;
  }

  return (
    <>
      <TabsContent value="overview" className="flex-1 min-h-0 overflow-hidden">
        <SkinSlot
          name="clusterOverview"
          fallback={<PaneSpinner />}
          cache={cache}
          onNavigate={onNavigate}
          clusters={clusters}
          activeCluster={activeCluster}
          activeClusterData={activeClusterData}
          status={status}
          onSwitchCluster={onSwitchCluster}
          onSwitchContext={onSwitchContext}
          running={running}
        />
      </TabsContent>
      <TabsContent value="deploys" className="flex-1 min-h-0 overflow-hidden">
        <ClusterDeploys cache={cache} />
      </TabsContent>
      <TabsContent value="health" className="flex-1 min-h-0 overflow-hidden">
        <ClusterHealth cache={cache} expanded />
      </TabsContent>
      <TabsContent value="output" className="flex-1 min-h-0 overflow-hidden">
        <SessionOutputPane
          output={output}
          running={running}
          emptyMessage="Cluster operation output will appear here"
          outputRef={outputRef}
        />
      </TabsContent>
    </>
  );
}

/**
 * Clusters destination: the former ClusterPanel rendered full-page in the shell
 * content area (Sheet/expand-pill chrome removed). Mounting the route loads
 * cluster data; polling and command streaming behave as before.
 */
export function ClustersView() {
  const [clusters, setClusters] = useState<GolemCluster[]>([]);
  const [activeCluster, setActiveCluster] = useState('');
  const [status, setStatus] = useState<GolemClusterStatus>();
  const [output, setOutput] = useState<OutputLine[]>([]);
  const [running, setRunning] = useState(false);
  const [clustersLoading, setClustersLoading] = useState(true);
  const [error, setError] = useState('');
  const [subTab, setSubTab] = useState<ClusterSubTab>('overview');
  const [pollInterval, setPollInterval] = useState(300);
  const { cache, failedReads } = useClusterData(pollInterval);
  const outputRef = useRef<HTMLDivElement>(null);

  useTopbar(
    useMemo(() => ({ subtitle: activeCluster || undefined, showSearch: false }), [activeCluster]),
  );

  useEffect(() => {
    if (running && outputRef.current) {
      outputRef.current.scrollTop = outputRef.current.scrollHeight;
    }
  }, [output, running]);

  const fetchClusters = useCallback(() => {
    setClustersLoading(true);
    setError('');
    api.getGolemClusters()
      .then((data) => {
        setClusters(data.clusters || []);
        setActiveCluster(data.active || '');
        setStatus(data.status);
      })
      .catch((err) => setError(err.message || 'Failed to load clusters'))
      .finally(() => setClustersLoading(false));
  }, []);

  useEffect(() => {
    api.getConfig().then(cfg => {
      if (cfg.cluster_poll_interval !== undefined) {
        setPollInterval(cfg.cluster_poll_interval);
      }
    }).catch(() => {});
  }, []);

  useEffect(() => {
    fetchClusters();
  }, [fetchClusters]);

  const callbacks = buildStreamCallbacks(setOutput);

  const runCommand = useCallback(async (cmd: string) => {
    if (running) return;

    setOutput(prev => [...prev, { text: `$ ${cmd}`, stream: 'command', timestamp: nowTimestamp() }]);
    setRunning(true);

    try {
      await streamCommand({
        command: cmd,
        repo: '/tmp',
        ...callbacks,
        onJob: () => void refreshJobs(),
        onDone: (exitCode, duration) => {
          callbacks.onDone(exitCode, duration);
          if (exitCode === 0) fetchClusters();
        },
      });
    } catch (err) {
      setOutput(prev => [...prev, { text: `Error: ${errorMessage(err, UNKNOWN_CAUSE)}`, stream: 'stderr' }]);
    } finally {
      setRunning(false);
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [running, fetchClusters]);

  const switchTo = (name: string) => {
    if (running) return;
    setSubTab('output');
    runCommand(`gol cluster switch ${name}`);
  };

  const handleSwitch = (name: string) => {
    if (name !== activeCluster) switchTo(name);
  };

  const activeClusterData = clusters.find(c => c.name === activeCluster);

  return (
    <div className="flex flex-col h-full min-h-0">
      <Tabs
        value={subTab}
        onValueChange={(value) => setSubTab(value as ClusterSubTab)}
        orientation="vertical"
        className="flex-1 flex flex-row min-h-0"
      >
        <ShellRail items={SUBTABS} aria-label="Cluster sections" />
        <div className="flex-1 min-w-0 min-h-0 overflow-hidden flex flex-col">
          <FailedReads names={failedReads} />
          <ClusterPanes
            clustersLoading={clustersLoading}
            error={error}
            cache={cache}
            clusters={clusters}
            activeCluster={activeCluster}
            activeClusterData={activeClusterData}
            onNavigate={(tab) => setSubTab(tab as ClusterSubTab)}
            status={status}
            onSwitchCluster={handleSwitch}
            onSwitchContext={() => switchTo(activeCluster)}
            running={running}
            output={output}
            outputRef={outputRef}
          />
        </div>
      </Tabs>
    </div>
  );
}
