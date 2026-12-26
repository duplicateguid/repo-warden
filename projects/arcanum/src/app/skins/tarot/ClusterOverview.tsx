/**
 * The Tarot cluster overview: the active cluster and its nodes as cards, each
 * application as a slip, and what is going wrong as paper tables. It takes the
 * same props as the Ledger overview and fetches nothing.
 */
import type { GolemCluster, GolemClusterStatus } from '../../api/client';
import type { ClusterOverviewProps } from '../../components/cluster/ClusterOverview';
import { ContextBadge, DriftNotice, PluginMissingHint } from '../../components/cluster/ContextStatus';
import { ResourceBar } from '../../components/cluster/ClusterWidgets';
import { chartCount, eventKey, formatEventAge, groupChartsByRepo, isCriticalReason } from '../../components/cluster/clusterFormat';
import { ClusterSwitcher, HealthSummary } from '../../components/cluster/overviewParts';
import { CLUSTER_COLORS, type ChartMapping, type NodeResource, type ProblemPod, type WarningEvent } from '../../components/cluster/types';
import { accentAction } from '../../lib/controls';
import { DataTable, type DataColumn } from '../primitives/DataTable';
import { EntityCard } from '../primitives/EntityCard';
import { Slip } from '../primitives/Slip';
import { Surface } from '../primitives/Surface';
import { SurfaceHeader } from '../primitives/SurfaceHeader';

const ACTIVE_KIND = 'Active cluster';
const NODE_KIND = 'Node';
const PODS_TITLE = 'Problem Pods';
const EVENTS_TITLE = 'Warning Events';
const CARD_GRID = 'grid grid-cols-[repeat(auto-fill,minmax(14rem,1fr))] gap-3';
const DETAIL_TEXT = 'w-full space-y-0.5 break-words text-[12px] text-[var(--arc-text-secondary)]';

const POD_COLUMNS: DataColumn<ProblemPod>[] = [
  {
    id: 'pod',
    header: 'Pod',
    grow: true,
    title: (pod) => pod.name,
    cell: (pod) => {
      const critical = isCriticalReason(pod.reason);
      return (
        <>
          <span aria-hidden="true" style={{ color: critical ? CLUSTER_COLORS.critical : CLUSTER_COLORS.warning }}>
            {critical ? '✗ ' : '⚠ '}
          </span>
          {pod.name}
        </>
      );
    },
  },
  { id: 'namespace', header: 'Namespace', cell: (pod) => pod.namespace },
  { id: 'status', header: 'Status', cell: (pod) => pod.reason || pod.status },
  { id: 'restarts', header: 'Restarts', numeric: true, cell: (pod) => pod.restarts },
  { id: 'image', header: 'Image', title: (pod) => pod.image, cell: (pod) => pod.image.split('/').pop() },
];

const EVENT_COLUMNS: DataColumn<WarningEvent>[] = [
  { id: 'age', header: 'Age', cell: (event) => formatEventAge(event.lastSeen) },
  { id: 'object', header: 'Object', cell: (event) => event.object },
  { id: 'reason', header: 'Reason', cell: (event) => event.reason },
  { id: 'message', header: 'Message', grow: true, cell: (event) => event.message },
  { id: 'count', header: 'Count', numeric: true, cell: (event) => event.count },
];

interface ActiveCardProps {
  cluster: GolemCluster;
  status?: GolemClusterStatus;
  running: boolean;
  onSwitchContext: () => void;
}

function ActiveClusterCard({ cluster, status, running, onSwitchContext }: Readonly<ActiveCardProps>) {
  return (
    <EntityCard name={cluster.name} kind={ACTIVE_KIND} sigil={cluster.name}>
      <ContextBadge status={status} />
      <div className={DETAIL_TEXT}>
        {cluster.kubeContext && <p>Context: {cluster.kubeContext}</p>}
        {cluster.registries?.length > 0 && <p>Registries: {cluster.registries.join(', ')}</p>}
      </div>
      <DriftNotice status={status} running={running} onSwitchContext={onSwitchContext} />
    </EntityCard>
  );
}

function NodeCard({ node }: Readonly<{ node: NodeResource }>) {
  return (
    <EntityCard name={node.name} nameTitle={node.name} kind={NODE_KIND} sigil={node.name}>
      <div className="w-full space-y-1 text-left">
        <ResourceBar label="CPU" pct={node.cpuPct} usage={node.cpuUsage} />
        <ResourceBar label="MEM" pct={node.memPct} usage={node.memUsage} />
      </div>
      {node.condition && <p className="text-[11px] text-[var(--arc-accent-gold)]">⚠ {node.condition}</p>}
    </EntityCard>
  );
}

function ApplicationSlips({ charts }: Readonly<{ charts: ChartMapping[] }>) {
  if (charts.length === 0) return null;
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(18rem,1fr))] gap-3">
      {[...groupChartsByRepo(charts)].map(([repoName, repoCharts]) => (
        <Slip key={repoName} name={repoName} nameTitle={repoName} sigil={repoName} kind={chartCount(repoCharts.length)}>
          <ul className="max-w-[55%] shrink-0 text-right text-[11px] text-[var(--arc-text-secondary)]">
            {repoCharts.map((chart) => (
              <li key={chart.chartName} className="truncate" title={chart.chartName}>
                {chart.chartName}
                {chart.chartVersion && ` v${chart.chartVersion}`}
              </li>
            ))}
          </ul>
        </Slip>
      ))}
    </div>
  );
}

function ProblemPodsTable({ pods, onNavigate }: Readonly<{ pods: ProblemPod[]; onNavigate: (tab: string) => void }>) {
  return (
    <Surface aria-label={PODS_TITLE}>
      <SurfaceHeader
        title={PODS_TITLE}
        actions={
          pods.length > 0 && (
            <button type="button" onClick={() => onNavigate('health')} className={accentAction('blue', 'sm')}>
              View in Health
            </button>
          )
        }
      />
      <DataTable
        label={PODS_TITLE}
        columns={POD_COLUMNS}
        rows={pods}
        rowKey={(pod) => `${pod.namespace}/${pod.name}`}
        empty="All pods healthy ✓"
      />
    </Surface>
  );
}

function WarningEventsTable({ events }: Readonly<{ events: WarningEvent[] }>) {
  return (
    <Surface aria-label={EVENTS_TITLE}>
      <SurfaceHeader title={EVENTS_TITLE} />
      <DataTable label={EVENTS_TITLE} columns={EVENT_COLUMNS} rows={events} rowKey={eventKey} empty="No warning events" />
    </Surface>
  );
}

export function ClusterOverview({ cache, onNavigate, clusters, activeCluster, activeClusterData, status, onSwitchCluster, onSwitchContext, running }: Readonly<ClusterOverviewProps>) {
  const pluginMissing = status?.state === 'unavailable';
  const live = cache.loaded && !!cache.health?.available;
  const nodes = live ? cache.nodeResources : [];

  return (
    <div className="h-full overflow-y-auto pb-3">
      <HealthSummary cache={cache} onNavigate={onNavigate} />
      <div className="space-y-4 px-4 py-2">
        <div className={CARD_GRID}>
          {activeClusterData && (
            <ActiveClusterCard cluster={activeClusterData} status={status} running={running} onSwitchContext={onSwitchContext} />
          )}
          {nodes.map((node) => <NodeCard key={node.name} node={node} />)}
        </div>
        {live && (
          <>
            <ApplicationSlips charts={cache.charts} />
            <ProblemPodsTable pods={cache.problemPods} onNavigate={onNavigate} />
            <WarningEventsTable events={cache.events} />
          </>
        )}
      </div>
      {pluginMissing && <PluginMissingHint />}
      <ClusterSwitcher
        clusters={clusters}
        activeCluster={activeCluster}
        disabled={running || pluginMissing}
        onSwitchCluster={onSwitchCluster}
      />
    </div>
  );
}
