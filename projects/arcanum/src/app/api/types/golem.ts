export interface GolemCluster {
  name: string;
  kubeContext: string;
  registries: string[];
}

export type GolemClusterState =
  | 'aligned'
  | 'drifted'
  | 'unknown'
  | 'not-applicable'
  | 'no-active-cluster'
  | 'unavailable';

/** Kube-context drift as reported by `gol cluster status`. */
export interface GolemClusterStatus {
  state: GolemClusterState;
  currentContext: string;
  expectedContext: string;
  remedy: string;
}

export interface GolemClustersResponse {
  active: string;
  clusters: GolemCluster[];
  status: GolemClusterStatus;
}

export interface GolemStatsBar {
  at: string;
  seconds: number;
  passed: boolean;
}

export interface GolemAchievement {
  id: string;
  title: string;
  description: string;
  earned: boolean;
  /** 0 to 1 */
  progress: number;
  detail?: string;
  /** This and the fields below are set only when golem worked the achievement out. */
  group?: 'runs' | 'security';
  /** The tier reached; absent before the first one. */
  tier?: GolemTier;
  /** Absent for an achievement without tiers. */
  tiers?: GolemTier[];
  /** The badge as SVG. Show it as an image from a data URI, never as markup. */
  icon?: string;
  /**
   * When the tier it now has was earned, in RFC 3339. Only golem-stats 1.4.0
   * or later says; absent when not earned or unknown.
   */
  earnedAt?: string;
}

export type GolemTier = 'bronze' | 'silver' | 'gold';

/** A project, image or chart; `kind` is empty for a step that is none of these. */
export interface GolemWork {
  kind: '' | 'project' | 'image' | 'chart';
  name: string;
}

export interface GolemRunTotals {
  runs: number;
  passed: number;
  failed: number;
  stopped: number;
  seconds: number;
  /** The command that ran most often. */
  main: string;
  /** Median seconds of its passing runs. */
  typical: number;
}

export interface GolemRuns extends GolemRunTotals {
  latest: { at: string; seconds: number; result: 'passed' | 'failed' | 'stopped' }[];
  slowest: (GolemWork & { typical: number })[];
  failsMost: (GolemWork & { failed: number })[];
  /** Filled only across repositories, which Arcanum does not ask for. */
  repositories: (GolemRunTotals & { repo: string; lastRun: string; open: GolemCounts | null })[];
}

export interface GolemReliability {
  flaky: (GolemWork & { repo: string; times: number })[];
  flakyReruns: number;
  lostSeconds: number;
  recoverySeconds: number;
  recoveries: number;
  stopped: number;
  stoppedSeconds: number;
  /** 0 to 1 */
  stoppedShare: number;
}

export interface GolemPeriod {
  runs: number;
  passed: number;
  failed: number;
  typical: number;
  /** 0 to 1 */
  passRate: number;
}

export interface GolemTiming {
  trend: {
    available: boolean;
    command: string;
    /** By which share the typical time grew; negative when faster. */
    typical: number | null;
    /** Difference of the pass shares. */
    passRate: number | null;
    now: GolemPeriod;
    before: GolemPeriod;
  };
  stepShare: { step: string; seconds: number; share: number }[];
  parallelism: { step: string; atOnce: number }[];
  /** 24 hours from midnight, and 7 weekdays from Monday. */
  busiest: { hours: number[]; weekdays: number[] };
  byGol: { version: string; runs: number; typical: number }[];
  deploys: { count: number; perWeek: number; gapSeconds: number; gaps: number };
}

export interface GolemCounts {
  critical: number;
  high: number;
  medium: number;
  low: number;
  negligible: number;
  unknown: number;
}

export interface GolemTarget {
  repo: string;
  kind: 'repo' | 'image' | 'filesystem';
  name: string;
}

export interface GolemSecurity {
  /** False when there are no scans; the rest is then empty. */
  available: boolean;
  /** 'summary' scans keep no single findings. */
  detail: '' | 'full' | 'summary';
  scans: number;
  lastScan: string | null;
  db: string | null;
  counts: GolemCounts;
  fixable: number;
  history: { at: string; counts: GolemCounts }[];
  /** At most one entry. */
  oldest: {
    id: string;
    severity: string;
    package: string;
    version: string;
    type: string;
    fixedIn: string;
    repo: string;
    kind: GolemTarget['kind'];
    target: string;
    firstSeen: string;
  }[];
  targets: (GolemTarget & { counts: GolemCounts })[];
  packages: { package: string; counts: GolemCounts }[];
  timeToFix: Partial<Record<keyof GolemCounts, { seconds: number; fixed: number }>>;
  new: number;
  fixed: number;
  coverage: { scanned: number; built: number; missing: { repo: string; name: string }[] };
  sizes: (GolemTarget & { first: number; latest: number })[];
  withSymbols: number;
  latestTargets: number;
}

/** What only golem works out, as `gol stats --json` prints it. */
export interface GolemStatsDetail {
  runs: GolemRuns;
  reliability: GolemReliability;
  timing: GolemTiming;
  security: GolemSecurity;
}

/** A summary of the golem runs saved on this machine for one repo. */
export interface GolemStatsSummary {
  /** The window in days; 0 covers every saved run. */
  days: number;
  runs: number;
  /** Percent of runs that passed. */
  passRate: number;
  totalSeconds: number;
  typicalCommand?: string;
  typicalSeconds: number;
  latest: GolemStatsBar[];
  longestSeconds: number;
  latestFailed: number;
  slowest: { name: string; seconds: number }[];
  failsMost: { name: string; count: number }[];
  achievements: GolemAchievement[];
}

export interface GolemStatsResponse {
  /** False when golem has saved nothing for this repo. */
  available: boolean;
  summary: GolemStatsSummary;
  /** Absent when `gol stats --json` did not answer and arc summarised the runs itself. */
  golem?: GolemStatsDetail;
}
