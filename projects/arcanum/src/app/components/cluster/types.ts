// Cluster aspect shared types — matches backend JSON responses.

// --- Health ---

export interface ClusterHealthResponse {
  available: boolean;
  error?: string;
  nodes: NodeSummary;
  pods: PodSummary;
}

export interface NodeSummary {
  total: number;
  ready: number;
}

export interface PodSummary {
  running: number;
  pending: number;
  failed: number;
  total: number;
}

// --- Problem Pods ---

export interface ProblemPodsResponse {
  available: boolean;
  error?: string;
  pods: ProblemPod[];
}

export interface ProblemPod {
  name: string;
  namespace: string;
  status: string;
  reason: string;
  restarts: number;
  image: string;
  node: string;
  age: string;
}

// --- Node Resources ---

export interface NodeResourcesResponse {
  available: boolean;
  error?: string;
  nodes: NodeResource[];
}

export interface NodeResource {
  name: string;
  cpuUsage: string;
  cpuTotal: string;
  cpuPct: number;
  memUsage: string;
  memTotal: string;
  memPct: number;
  condition: string;
}

// --- Events ---

export interface ClusterEventsResponse {
  available: boolean;
  error?: string;
  events: WarningEvent[];
}

export interface WarningEvent {
  type: string;
  reason: string;
  object: string;
  message: string;
  count: number;
  firstSeen: string;
  lastSeen: string;
  namespace: string;
}

// --- Charts ---

export interface ChartMapping {
  chartName: string;
  chartVersion: string;
  repoPath: string;
  repoName: string;
}

export interface ClusterChartsResponse {
  charts: ChartMapping[];
}

// --- Helm Releases ---

export interface HelmReleasesResponse {
  available: boolean;
  error?: string;
  releases: HelmRelease[];
}

export interface HelmRelease {
  name: string;
  namespace: string;
  revision: string;
  updated: string;
  status: string;
  chart: string;
  app_version: string;
}

// --- Deploy Drift ---

export interface DeployDriftResponse {
  available: boolean;
  error?: string;
  drifts: DeployDrift[];
}

export interface DeployDrift {
  chartName: string;
  repoName: string;
  deployedVersion: string;
  repoVersion: string;
}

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
