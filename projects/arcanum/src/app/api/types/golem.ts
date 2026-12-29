export type {
  GolemAchievement,
  GolemCluster,
  GolemClusterState,
  GolemClusterStatus,
  GolemClustersResponse,
  GolemStatsBar,
  GolemStatsResponse,
  GolemStatsSummary,
  GolemTier,
} from '../generated/golem';

// What `gol stats --json` prints. The server passes it on unread, so there is no
// Go type to generate it from.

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
