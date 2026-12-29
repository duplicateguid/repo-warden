import type {
  ChartMapping,
  ClusterHealthResponse,
  DeployDrift,
  HelmRelease,
  NodeResource,
  ProblemPod,
  WarningEvent,
} from '../../api/generated/cluster';

export type * from '../../api/generated/cluster';

// --- Subtab type ---

export type ClusterSubTab = 'overview' | 'deploys' | 'health' | 'output';

// --- Centralized data cache for all subtabs ---

export interface ClusterDataCache {
  health: ClusterHealthResponse | null;
  charts: ChartMapping[];
  releases: HelmRelease[];
  drifts: DeployDrift[];
  problemPods: ProblemPod[];
  nodeResources: NodeResource[];
  events: WarningEvent[];
  /** Whether initial fetch has completed at least once */
  loaded: boolean;
}

export const EMPTY_CACHE: ClusterDataCache = {
  health: null,
  charts: [],
  releases: [],
  drifts: [],
  problemPods: [],
  nodeResources: [],
  events: [],
  loaded: false,
};

// --- Severity for hero banner ---

export type ClusterSeverity = 'healthy' | 'warning' | 'critical';

export function computeSeverity(health: ClusterHealthResponse): ClusterSeverity {
  if (!health.available) return 'warning';
  if (health.pods.failed > 0) return 'critical';
  if (health.pods.pending > 0 || health.nodes.ready < health.nodes.total) return 'warning';
  return 'healthy';
}

// --- Color tokens (Tokyonight) ---

export const CLUSTER_COLORS = {
  healthy: 'var(--arc-accent-green)',
  warning: 'var(--arc-accent-gold)',
  critical: 'var(--arc-accent-red)',
  info: 'var(--arc-accent-blue)',
  accent: 'var(--arc-accent-cyan)',
  purple: 'var(--arc-accent-purple)',
} as const;
