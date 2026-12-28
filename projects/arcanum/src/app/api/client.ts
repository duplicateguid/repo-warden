import { authHeaders, fetchWithAuth, getAuthToken } from '../lib/authToken';
import type { WorktreeState } from '../lib/familiar-constants';

const API_BASE = '/api';

export interface WorktreeInfo {
  path: string;
  branch: string;
  head: string;
  isMain: boolean;
  isBare: boolean;
  detached: boolean;
  locked: boolean;
  lockReason?: string;
  prunable: boolean;
  prunableReason?: string;
  merged: boolean;
  /** Clean, and on a branch with no commits of its own since it was created. Absent means not. */
  fresh?: boolean;
  status: 'clean' | 'uncommitted' | 'ahead' | 'behind' | 'diverged' | 'conflict' | '';
  uncommittedChanges: number;
}

// Familiars: live agent sessions and the worktrees they are in. These mirror
// internal/familiar/types.go.

// The values read at module load live in lib/familiar-constants.
export { NOTIFICATION_FAMILIAR_CHANGED, WORKTREE_STATES, type WorktreeState } from '../lib/familiar-constants';

export type SessionStatus = 'busy' | 'idle' | 'waiting';

/**
 * Who made a session or worktree. A row with a session takes the session's
 * origin; a worktree without one is `claude` when it is under
 * `<repo>/.claude/worktrees`, otherwise `user`.
 */
export type Origin = 'claude-desktop' | 'claude-cli' | 'claude' | 'user' | 'unknown';

// Defined beside the category rules that file the type under its category.
export { NOTIFICATION_SESSION_WAITING, SESSION_WAITING_CATEGORY } from '../lib/notification-types';

/** One live agent session. Times are RFC 3339 strings. */
export interface Session {
  id: string;
  name: string;
  cwd: string;
  status: SessionStatus;
  /** Set only while `status` is `waiting`. */
  waitingFor?: string;
  statusSince: string;
  startedAt: string;
  origin: Origin;
  /** The desktop app's id for a session it runs; the server checks its form. */
  hostSessionId?: string;
}

export interface PRRef {
  number: number;
  url: string;
  /** As GitHub reports it: OPEN, CLOSED or MERGED. */
  state: string;
  isDraft: boolean;
  title?: string;
  /** The checks of the head commit: `pass`, `fail` or `pending`. Absent without checks. */
  checks?: string;
  /** GitHub's review decision: APPROVED, CHANGES_REQUESTED or REVIEW_REQUIRED. */
  review?: string;
}

/** A worktree with its upstream and commit details. */
export interface WorktreeDetail extends WorktreeInfo {
  ahead: number;
  behind: number;
  lastCommitAt?: string;
  /** The commit at HEAD, absent when unknown. */
  lastCommit?: { subject: string; at: string };
  /** `ahead` and `behind` were counted against an upstream. Absent means they were not. */
  hasUpstream?: boolean;
  /** The upstream branch was deleted on the remote. */
  remoteGone: boolean;
}

/** One entry of the per-repo worktrees response. */
export interface RepoWorktree extends WorktreeDetail {
  /** Absent for the main or a bare worktree that has no live session. */
  state?: WorktreeState;
  stateSince?: string;
  /** The most urgent live session in this worktree. */
  session?: Session;
  pr?: PRRef;
  /** As `Familiar.nothingToLose`. */
  nothingToLose?: boolean;
}

/**
 * One row of GET /api/familiars: a live session (with its worktree when it is in
 * a tracked repo), or a linked worktree that has no live session.
 */
export interface Familiar {
  /** The session id, or `<repoId>:<worktree path>` for a row without a session. */
  id: string;
  state: WorktreeState;
  /** The session's `statusSince`, or the last commit time without a session. */
  stateSince?: string;
  origin: Origin;
  /** `repoId`, `repoName` and `worktree` are absent for an unattached session. */
  repoId?: string;
  repoName?: string;
  session?: Session;
  worktree?: WorktreeDetail;
  pr?: PRRef;
  /**
   * A parked worktree that is clean, fully pushed, not locked, holds nothing
   * else and has no live session, so that a prune with `includeParked` removes
   * it. Absent means false.
   */
  nothingToLose?: boolean;
  /**
   * What Clean up, without parked worktrees, would do with this row's worktree.
   * Absent for a main or bare checkout and for a row without a worktree.
   */
  cleanup?: { wouldRemove: boolean; keptReason?: string };
  /**
   * The id of the session that started this row's session or subagent
   * worktree, when that session is listed (`session.id` of another row).
   */
  parent?: string;
  /** The starting session's name, when it is not listed and its name is known. */
  parentName?: string;
}

export interface FamiliarsResponse {
  /** False when there is no session registry, so the destination is hidden. */
  available: boolean;
  /** Rows in tracked repos, most urgent first. */
  rows: Familiar[];
  /** Sessions whose directory is in no tracked repo. */
  unattached: Familiar[];
  /**
   * Rows plus unattached, per state, with every state present. `needs-you` is
   * therefore the number of waiting sessions (the Summons count).
   */
  counts: Record<WorktreeState, number>;
  /** When the session registry was last read (RFC 3339); absent if never. */
  sessionsCheckedAt?: string;
  /** The oldest worktree read among the tracked repositories; absent if none. */
  worktreesReadAt?: string;
}

/** Body of POST /repos/{id}/terminal; without a path the main checkout opens. */
export interface TerminalRequest {
  path?: string;
}

/** Response of POST /repos/{id}/terminal. */
export interface TerminalResponse {
  method: 'terminal-emulator';
  /** The terminal emulator whose window was opened. */
  terminal: string;
}

/** `ApiError.code` of a refusal to resume a session that is still running. */
export const SESSION_LIVE_CODE = 'session_live';

/** Response of POST /familiars/{sessionId}/resume. */
export interface ResumeResponse {
  method: 'terminal-emulator' | 'clipboard';
  /** The terminal emulator whose window was opened. */
  terminal?: string;
  /** The command to copy when no window could be opened. */
  command?: string;
}

export interface PruneSkip {
  path: string;
  reason: string;
}

/** Response of POST /repos/{id}/worktrees/prune. */
export interface PruneResponse {
  worktrees: RepoWorktree[];
  /** Paths of the removed worktrees. */
  removed: string[];
  skipped: PruneSkip[];
}

export interface Repository {
  id: string;
  name: string;
  path: string;
  branch: string;
  status: 'clean' | 'uncommitted' | 'ahead' | 'behind' | 'diverged' | 'conflict';
  lastCommit: string;
  lastPull: string;
  ahead: number;
  behind: number;
  uncommittedChanges: number;
  isGitHub: boolean;
  hasGolem: boolean;
  /** A Hugo site under docs/ that the docs server can serve. */
  hasDocs?: boolean;
  headCommit: string;
  securitySummary?: { critical: number; high: number; medium: number; low: number; negligible: number; total: number } | null;
  securityStatus?: string;
  remoteUrl: string;
  remoteProtocol: 'ssh' | 'https' | 'unknown';
  isWorktree?: boolean;
  mainRepoPath?: string;
  worktrees?: WorktreeInfo[];
  /**
   * The most urgent state among the repo's worktrees. Only the repo list sends
   * this and `worktreeCount`; single-repo responses omit them.
   */
  worktreeState?: WorktreeState;
  /** Linked worktrees, not counting the main checkout. */
  worktreeCount?: number;
  version?: string;
}

export interface ScanResult {
  found: number;
  added: number;
  removed: number;
  repos: string[];
  /** Registered scan roots that no longer exist on disk and were skipped. */
  missing?: string[];
}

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

export interface PRDisplayFields {
  review_decision: boolean;
  ci_status: boolean;
  diff_stats: boolean;
  age: boolean;
  target_branch: boolean;
  draft: boolean;
}

/** Selectable layout for the Pull Requests list. */
export type PRLayout = 'current' | 'a' | 'b' | 'c';

export interface RepoEntry {
  path: string;
  ecosystems?: string[];
  ecosystemPaths?: Record<string, string[]>;
}

export interface AppConfig {
  repos: RepoEntry[];
  scan_roots: string[];
  pinned_repos: string[];
  auto_sync_excluded_repos?: string[];
  server_port: number;
  refresh_interval: number;
  max_session_size_mb: number;
  terminal_emulator: string;
  pr_display: PRDisplayFields;
  pr_cache_ttl_minutes?: number;
  pr_expanded_view?: boolean;
  pr_layout?: PRLayout;
  cantrips?: Record<string, Cantrip>;
  cluster_poll_interval: number;
  auto_update?: boolean;
  /** Scheduled sync and `arc sync` remove landed and orphaned worktrees; off by default. */
  worktree_auto_prune?: boolean;
  appearance?: AppearanceConfig;
  /** AI coding CLI driven for agent workflows such as "Fix CVEs". */
  agent_cli?: AgentCli;
  claude?: ClaudeConfig;
  copilot?: CopilotConfig;
  theme: string;
}

/** AI coding CLIs arcanum can drive (config.yaml `agent_cli`). */
export type AgentCli = 'claude' | 'copilot';

/** Claude CLI settings (config.yaml `claude` section). */
export interface ClaudeConfig {
  /** Passed to `claude --model`; `default` leaves the choice to the CLI. */
  model?: string;
}

/** Copilot integration settings (config.yaml `copilot` section). */
export interface CopilotConfig {
  /** Model id used by the security tab's "Fix CVEs" workflow; `auto` lets Copilot choose. */
  model?: string;
}

/** A Copilot model the installed CLI can actually use. */
export interface CopilotModel {
  id: string;
  name: string;
}

/**
 * Copilot models available to the "Fix CVEs" workflow (GET /copilot/models).
 * `models` only contains models this account may actually use, not every
 * identifier the CLI recognises. `resolved` is the model that will actually be
 * used — a retired `configured` model is auto-upgraded, in which case
 * `corrected` is true. `source` is `cli` for a live, authoritative list from the
 * installed Copilot CLI, `stale` for real models served from an expired cache
 * because discovery is currently failing (non-authoritative, so the backend
 * does not auto-correct in this state), and `fallback` for the built-in list
 * used when discovery is unavailable.
 */
export interface CopilotModels {
  models: CopilotModel[];
  configured: string;
  resolved: string;
  corrected: boolean;
  source: string;
}

export interface AppearanceConfig {
  ui_font: string;
  ui_font_size: number;
  code_font: string;
  code_font_size: number;
  terminal_font: string;
  terminal_font_size: number;
  sidebar_icon_size: string;
  workspace_width: string;
  density: string;
  show_version?: boolean;
  skin?: string;
  /** Superseded by `skin`: still read from an older config, never written. */
  card_style?: string;
  card_font?: string;
  card_font_size?: number;
  label_custom?: boolean;
  label_ai?: boolean;
  label_state?: boolean;
  background_glyphs?: string;
}

/** A repository's card label: `custom` is typed by the user, `suggested` by the AI CLI. */
export interface RepoLabel {
  custom: string;
  suggested: string;
}

export interface Cantrip {
  description: string;
  run: string;
  scope: string;
  group?: string;
  output?: string;
  trigger?: string;
  ecosystem?: string;
  condition?: string;
  /** Shown in place of the cantrip when its condition fails. */
  reason?: string;
  confirm?: boolean;
  detach?: boolean;
  repos?: string;
  core?: boolean;
}

export interface CantripResult {
  name: string;
  repo: string;
  output: string;
  exitCode: number;
  duration: number;
  error?: string;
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

export type DocsStatus = 'stopped' | 'starting' | 'running' | 'failed';

/** The one docs server arc runs: which repo it serves, where, and how it is doing. */
export interface DocsState {
  status: DocsStatus;
  repoId?: string;
  repoName?: string;
  url?: string;
  error?: string;
}

export interface PRInfo {
  number: number;
  title: string;
  state: string;
  url: string;
  reviewDecision: string;
  checkStatus: string;
  headBranch: string;
  isDraft: boolean;
  createdAt: string;
  additions: number;
  deletions: number;
  baseBranch: string;
}

export interface SearchPRInfo extends PRInfo {
  repoFullName: string;
  author: string;
  labels: string[];
  role: 'reviewer' | 'assignee' | 'author';
  isTracked: boolean;
  bodySnippet: string;
}

export interface BulkPRTarget {
  number: number;
  repo: string;
}

export interface BulkPRResult {
  repo: string;
  number: number;
  ok: boolean;
  error?: string;
}

export interface RefreshStatus {
  enabled: boolean;
  interval: number;
  running: boolean;
  lastRefreshed?: string;
  lastResult?: {
    totalRepos: number;
    totalUpdated: number;
    totalUpToDate: number;
    totalSkipped: number;
    totalNoUpstream: number;
    totalErrors: number;
    finishedAt: string;
  };
}

export interface RefreshSummary {
  totalRepos: number;
  totalUpdated: number;
  totalUpToDate: number;
  totalSkipped: number;
  totalNoUpstream: number;
  totalErrors: number;
  finishedAt: string;
}

export class ApiError extends Error {
  /**
   * `code` is the server's stable machine-readable reason, when it sent one.
   * It exists so a caller can branch on *which* refusal it got without matching
   * on the human message, which is meant to stay rewordable.
   */
  constructor(
    public status: number,
    message: string,
    public code?: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const res = await fetchWithAuth(`${API_BASE}${path}`, {
    headers: authHeaders(),
    ...options,
  });

  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: res.statusText }));
    const message = body.error || res.statusText;
    if (isServerFailure(res.status, path)) {
      reportUsage({ kind: 'error', source: 'API', message: `${options?.method ?? 'GET'} ${stripQuery(path)}: ${message}` });
    }
    throw new ApiError(res.status, message, body.code);
  }

  // A 204 has no body to parse; its callers expect nothing.
  if (res.status === NO_CONTENT_STATUS) return undefined as T;
  return res.json();
}

const STATS_PATH = '/stats';
const STATS_EVENTS_PATH = `${STATS_PATH}/events`;
const SERVER_ERROR_STATUS = 500;
const NO_CONTENT_STATUS = 204;

function stripQuery(path: string): string {
  return path.split('?')[0];
}

/** A 5xx from anything but the stats endpoints, which must not report on themselves. */
function isServerFailure(status: number, path: string): boolean {
  return status >= SERVER_ERROR_STATUS && !path.startsWith(STATS_PATH);
}

/** One thing the Stats view counts: a feature being used, or an error shown. */
export type UsageEvent =
  | { kind: 'feature'; name: string }
  | { kind: 'error'; source: string; message: string };

/**
 * Records a usage event on this machine. It never throws and is never
 * awaited: losing a statistic must not affect the action that produced it.
 */
export function reportUsage(event: UsageEvent): void {
  try {
    fetchWithAuth(`${API_BASE}${STATS_EVENTS_PATH}`, {
      method: 'POST',
      headers: authHeaders(),
      body: JSON.stringify(event),
    }).catch(() => undefined);
  } catch {
    // Nothing to do: statistics are best-effort.
  }
}

export interface UsageCounterRow {
  name: string;
  count: number;
  last: string;
}

export interface UsageErrorGroup {
  source: string;
  message: string;
  count: number;
  last: string;
}

export interface UsageCantripRow {
  name: string;
  runs: number;
  failed: number;
  medianMs: number;
  last: string;
}

/** Everything recorded about feature use, errors and cantrip runs on this machine. */
export interface UsageReport {
  since: string;
  features: UsageCounterRow[];
  errors: UsageErrorGroup[];
  cantrips: UsageCantripRow[];
  days: { date: string; count: number }[];
}

/** Handlers driven by the security-fix status SSE stream. */
export interface FixStatusHandlers {
  onStep?: (data: { step: number; status: string; message: string }) => void;
  onOutput?: (line: string) => void;
  onDone?: (data: { status: string; prURL?: string; error?: string }) => void;
  onError?: () => void;
  onHeartbeat?: () => void;
}

/** True when an SSE block is a heartbeat comment (a line starting with ':'). */
export function isSSEHeartbeat(block: string): boolean {
  return block.trimStart().startsWith(':');
}

/** Parse a single SSE block into its `event`/`data` fields (empty strings when absent). */
export function parseSSEFrame(block: string): { event: string; data: string } {
  let event = '';
  let data = '';
  for (const line of block.split('\n')) {
    if (line.startsWith('event: ')) event = line.slice(7);
    else if (line.startsWith('data: ')) data = line.slice(6);
  }
  return { event, data };
}

/**
 * Routes one parsed SSE frame to the matching handler. Returns `true` when the
 * stream is complete (a `done` event) so the caller can stop reading.
 */
function dispatchFixStatusFrame(event: string, data: string, handlers: FixStatusHandlers): boolean {
  let parsed: { step?: number; status?: string; message?: string; line?: string; prURL?: string; error?: string };
  try {
    parsed = JSON.parse(data);
  } catch {
    return false; // skip malformed SSE
  }
  switch (event) {
    case 'step':
      handlers.onStep?.({ step: parsed.step ?? 0, status: parsed.status ?? '', message: parsed.message ?? '' });
      return false;
    case 'output':
      handlers.onOutput?.(parsed.line ?? '');
      return false;
    case 'done':
      handlers.onDone?.({ status: parsed.status ?? '', prURL: parsed.prURL, error: parsed.error });
      return true;
    default:
      return false;
  }
}

/** Process a single SSE block; returns `true` when the stream is complete. */
function processFixStatusBlock(block: string, handlers: FixStatusHandlers): boolean {
  if (isSSEHeartbeat(block)) {
    handlers.onHeartbeat?.();
    return false;
  }
  const { event, data } = parseSSEFrame(block);
  if (!event || !data) {
    return false;
  }
  return dispatchFixStatusFrame(event, data, handlers);
}

/** Reads the security-fix SSE body to completion, dispatching each block. */
async function readFixStatusStream(body: ReadableStream<Uint8Array>, handlers: FixStatusHandlers): Promise<void> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;

    buffer += decoder.decode(value, { stream: true });
    const parts = buffer.split('\n\n');
    buffer = parts.pop() || '';

    for (const part of parts) {
      if (processFixStatusBlock(part, handlers)) {
        return;
      }
    }
  }
}

export const api = {
  listRepos(): Promise<Repository[]> {
    return request<Repository[]>('/repos');
  },

  getGolemStats(repoId: string, days: number): Promise<GolemStatsResponse> {
    return request<GolemStatsResponse>(`/repos/${encodeURIComponent(repoId)}/golem-stats?days=${days}`);
  },

  /** Every stored card label, keyed by repo id. */
  getRepoLabels(): Promise<Record<string, RepoLabel>> {
    return request<Record<string, RepoLabel>>('/repo-labels');
  },

  /** Set or clear parts of a repo's card label; an absent field is left alone. */
  updateRepoLabel(repoId: string, patch: Partial<RepoLabel>): Promise<RepoLabel> {
    return request<RepoLabel>(`/repos/${encodeURIComponent(repoId)}/label`, { method: 'PUT', body: JSON.stringify(patch) });
  },

  /** Ask the configured AI CLI to suggest a card label for a repo. */
  suggestRepoLabel(repoId: string): Promise<RepoLabel> {
    return request<RepoLabel>(`/repos/${encodeURIComponent(repoId)}/label/suggest`, { method: 'POST' });
  },

  getUsageReport(days: number): Promise<UsageReport> {
    return request<UsageReport>(`${STATS_PATH}?days=${days}`);
  },

  async resetUsage(): Promise<void> {
    const res = await fetchWithAuth(`${API_BASE}${STATS_PATH}`, { method: 'DELETE', headers: authHeaders() });
    if (!res.ok) throw new ApiError(res.status, res.statusText);
  },

  getDocsStatus(): Promise<DocsState> {
    return request<DocsState>('/docs');
  },

  /** Serve a repo's docs with hugo, stopping any docs server already running. */
  startDocs(repoId: string): Promise<DocsState> {
    return request<DocsState>(`/repos/${encodeURIComponent(repoId)}/docs`, { method: 'POST' });
  },

  stopDocs(): Promise<DocsState> {
    return request<DocsState>('/docs', { method: 'DELETE' });
  },

  deleteRepo(id: string): Promise<{ deleted: string }> {
    return request<{ deleted: string }>(`/repos/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  getRepoStatus(id: string): Promise<Repository> {
    return request<Repository>(`/repos/${encodeURIComponent(id)}/status`);
  },

  pullRepo(id: string): Promise<Repository> {
    return request<Repository>(`/repos/${encodeURIComponent(id)}/pull`, {
      method: 'POST',
    });
  },

  switchToSSH(id: string): Promise<Repository> {
    return request<Repository>(`/repos/${encodeURIComponent(id)}/switch-to-ssh`, {
      method: 'POST',
    });
  },

  listWorktrees(id: string): Promise<{ worktrees: RepoWorktree[] }> {
    return request<{ worktrees: RepoWorktree[] }>(`/repos/${encodeURIComponent(id)}/worktrees`);
  },

  removeWorktree(id: string, path: string, force: boolean): Promise<{ worktrees: RepoWorktree[] }> {
    return request<{ worktrees: RepoWorktree[] }>(`/repos/${encodeURIComponent(id)}/worktrees`, {
      method: 'DELETE',
      body: JSON.stringify({ path, force }),
    });
  },

  /** `includeParked` also removes the parked worktrees with `nothingToLose`. */
  pruneWorktrees(id: string, options: { includeParked?: boolean } = {}): Promise<PruneResponse> {
    return request<PruneResponse>(`/repos/${encodeURIComponent(id)}/worktrees/prune`, {
      method: 'POST',
      ...(options.includeParked && { body: JSON.stringify({ includeParked: true }) }),
    });
  },

  scan(path?: string): Promise<ScanResult> {
    return request<ScanResult>('/scan', {
      method: 'POST',
      body: path ? JSON.stringify({ path }) : '{}',
    });
  },

  getConfig(): Promise<AppConfig> {
    return request<AppConfig>('/config');
  },

  updateConfig(config: Partial<AppConfig>): Promise<AppConfig> {
    return request<AppConfig>('/config', {
      method: 'PUT',
      body: JSON.stringify(config),
    });
  },

  getCopilotModels(): Promise<CopilotModels> {
    return request<CopilotModels>('/copilot/models');
  },

  getChangelog(tag?: string): Promise<{ body: string }> {
    const params = tag ? `?tag=${encodeURIComponent(tag)}` : '';
    return request<{ body: string }>(`/version/changelog${params}`);
  },

  forceUpdate(): Promise<{ status: string; version: string }> {
    return request<{ status: string; version: string }>('/update', {
      method: 'POST',
    });
  },

  getRefreshStatus(): Promise<RefreshStatus> {
    return request<RefreshStatus>('/refresh-status');
  },

  /** Open a terminal in the main checkout, or in the worktree at `worktreePath`. */
  openTerminal(id: string, worktreePath?: string): Promise<TerminalResponse> {
    const body: TerminalRequest | undefined = worktreePath ? { path: worktreePath } : undefined;
    return request<TerminalResponse>(`/repos/${encodeURIComponent(id)}/terminal`, {
      method: 'POST',
      body: body && JSON.stringify(body),
    });
  },

  /** Every live session and linked worktree across the tracked repos. */
  listFamiliars(): Promise<FamiliarsResponse> {
    return request<FamiliarsResponse>('/familiars');
  },

  /** Re-read the session registry and every tracked repository's worktrees. */
  refreshFamiliars(): Promise<void> {
    return request<void>('/familiars/refresh', { method: 'POST' });
  },

  /** Resume a session that has ended; a live one is refused with SESSION_LIVE_CODE. */
  resumeSession(sessionId: string): Promise<ResumeResponse> {
    return request<ResumeResponse>(`/familiars/${encodeURIComponent(sessionId)}/resume`, {
      method: 'POST',
    });
  },

  getLastCommit(id: string): Promise<{ message: string }> {
    return request<{ message: string }>(`/repos/${encodeURIComponent(id)}/last-commit`);
  },

  amendRepo(id: string, options?: { push?: boolean; message?: string }): Promise<Repository & { lastCommitMessage: string; pushed: boolean }> {
    return request<Repository & { lastCommitMessage: string; pushed: boolean }>(`/repos/${encodeURIComponent(id)}/amend`, {
      method: 'POST',
      body: JSON.stringify({ push: options?.push ?? true, message: options?.message ?? '' }),
    });
  },

  getRepoPR(id: string, branch?: string): Promise<{ pr: PRInfo | null }> {
    const q = branch ? `?branch=${encodeURIComponent(branch)}` : '';
    return request<{ pr: PRInfo | null }>(`/repos/${encodeURIComponent(id)}/pr${q}`);
  },

  syncRepo(id: string): Promise<{ result: { status: string; detail: string }; repo: Repository }> {
    return request<{ result: { status: string; detail: string }; repo: Repository }>(`/repos/${encodeURIComponent(id)}/sync`, {
      method: 'POST',
    });
  },

  runCantrip(name: string, repo: string): Promise<{ results: CantripResult[] }> {
    return request<{ results: CantripResult[] }>(`/cantrips/${encodeURIComponent(name)}/run`, {
      method: 'POST',
      body: JSON.stringify({ repo }),
    });
  },

  getCantrips(): Promise<Record<string, Cantrip>> {
    return request<Record<string, Cantrip>>('/cantrips');
  },

  checkCantripAvailability(repo: string): Promise<{ availability: Record<string, boolean> }> {
    return request<{ availability: Record<string, boolean> }>('/cantrips/availability', {
      method: 'POST',
      body: JSON.stringify({ repo }),
    });
  },

  listRunes(): Promise<{ runes: RuneInfo[] }> {
    return request<{ runes: RuneInfo[] }>('/runes');
  },

  listAspects(): Promise<{ aspects: AspectInfo[] }> {
    return request<{ aspects: AspectInfo[] }>('/aspects');
  },

  getGolemClusters(): Promise<GolemClustersResponse> {
    return request<GolemClustersResponse>('/golem/clusters');
  },

  // Session persistence
  getSession(id: string): Promise<RepoSession> {
    return request<RepoSession>(`/repos/${encodeURIComponent(id)}/session`);
  },

  getRecentSession(id: string, n = 10): Promise<RepoSession> {
    return request<RepoSession>(`/repos/${encodeURIComponent(id)}/session/recent?n=${n}`);
  },

  clearSession(id: string): Promise<{ status: string }> {
    return request<{ status: string }>(`/repos/${encodeURIComponent(id)}/session`, {
      method: 'DELETE',
    });
  },

  // Cluster health & management
  getClusterHealth(): Promise<import('../components/cluster/types').ClusterHealthResponse> {
    return request('/cluster/health');
  },

  getClusterPodProblems(): Promise<import('../components/cluster/types').ProblemPodsResponse> {
    return request('/cluster/pods/problems');
  },

  getClusterNodeResources(): Promise<import('../components/cluster/types').NodeResourcesResponse> {
    return request('/cluster/nodes/resources');
  },

  getClusterEvents(): Promise<import('../components/cluster/types').ClusterEventsResponse> {
    return request('/cluster/events');
  },

  getClusterCharts(): Promise<import('../components/cluster/types').ClusterChartsResponse> {
    return request('/cluster/charts');
  },

  getClusterHelmReleases(): Promise<import('../components/cluster/types').HelmReleasesResponse> {
    return request('/cluster/helm/releases');
  },

  getClusterDeployDrift(): Promise<import('../components/cluster/types').DeployDriftResponse> {
    return request('/cluster/deploys/drift');
  },

  getVersion(): Promise<{ version: string }> {
    return request<{ version: string }>('/version');
  },

  // Security scanning
  async getSecurityResults(repoId: string): Promise<import('../components/security/types').ScanResult | null> {
    const res = await fetchWithAuth(`${API_BASE}/repos/${encodeURIComponent(repoId)}/security`, { headers: authHeaders() });
    if (!res.ok) return null;
    return res.json();
  },

  async getSecurityStatus(repoId: string): Promise<{ status: string; repoId: string }> {
    return request<{ status: string; repoId: string }>(`/repos/${encodeURIComponent(repoId)}/security/status`);
  },

  async triggerSecurityScan(repoId: string, opts?: { rebuild?: boolean }): Promise<{ status: string }> {
    return request<{ status: string }>(`/repos/${encodeURIComponent(repoId)}/security/scan`, {
      method: 'POST',
      body: JSON.stringify({ rebuild: opts?.rebuild }),
    });
  },

  async triggerSecurityFix(repoId: string, cves: string[], opts?: { resume?: boolean; restart?: boolean }): Promise<{ status: string }> {
    return request<{ status: string }>(`/repos/${encodeURIComponent(repoId)}/security/fix`, {
      method: 'POST',
      body: JSON.stringify({ cves, resume: opts?.resume, restart: opts?.restart }),
    });
  },

  async cancelSecurityFix(repoId: string): Promise<{ status: string }> {
    return request<{ status: string }>(`/repos/${encodeURIComponent(repoId)}/security/fix/cancel`, {
      method: 'POST',
    });
  },

  postSync(updatedRepoIds: string[]): Promise<{ status: string }> {
    return request<{ status: string }>('/post-sync', {
      method: 'POST',
      body: JSON.stringify({ updatedRepoIds }),
    });
  },

  async getSecurityFixState(repoId: string): Promise<{ status: string; repoId?: string; step?: number; output?: string[]; prUrl?: string; error?: string; startedAt?: string; updatedAt?: string; worktreePath?: string; branchName?: string } | null> {
    const res = await fetchWithAuth(`${API_BASE}/repos/${encodeURIComponent(repoId)}/security/fix/state`, { headers: authHeaders() });
    if (!res.ok) return null;
    return res.json();
  },

  async clearSecurityFixState(repoId: string): Promise<{ status: string }> {
    return request<{ status: string }>(`/repos/${encodeURIComponent(repoId)}/security/fix-state`, {
      method: 'DELETE',
    });
  },

  /**
   * Opens an SSE connection to the fix status endpoint.
   * Returns an abort function to close the connection.
   */
  streamSecurityFixStatus(
    repoId: string,
    handlers: FixStatusHandlers,
  ): () => void {
    const controller = new AbortController();
    const url = `${API_BASE}/repos/${encodeURIComponent(repoId)}/security/fix/status`;

    (async () => {
      try {
        const token = getAuthToken();
        const headers: Record<string, string> = {};
        if (token) headers['Authorization'] = `Bearer ${token}`;

        const resp = await fetchWithAuth(url, {
          headers,
          signal: controller.signal,
        });
        if (!resp.ok || !resp.body) {
          handlers.onError?.();
          return;
        }

        await readFixStatusStream(resp.body, handlers);
      } catch {
        if (!controller.signal.aborted) {
          handlers.onError?.();
        }
      }
    })();

    return () => controller.abort();
  },

  listAssignedPRs(refresh?: boolean): Promise<{ prs: SearchPRInfo[]; trackedRepos: string[] }> {
    const query = refresh ? '?refresh=true' : '';
    return request<{ prs: SearchPRInfo[]; trackedRepos: string[] }>(`/prs${query}`);
  },

  bulkPRAction(action: 'auto-approve' | 'auto-complete', prs: BulkPRTarget[]): Promise<{ results: BulkPRResult[] }> {
    return request<{ results: BulkPRResult[] }>('/prs/bulk-action', {
      method: 'POST',
      body: JSON.stringify({ action, prs }),
    });
  },
};

export interface RuneInfo {
  name: string;
  version: string;
  shortDescription: string;
  enabled: boolean;
  author?: string;
  source?: { type: string; url?: string };
  subcommands?: string[];
}

export interface AspectInfo {
  name: string;
  version: string;
  shortDescription: string;
  enabled: boolean;
  type: string;
  author?: string;
  tabs?: { id: string; label: string }[];
  /** Essential built-in aspect. */
  core?: boolean;
  /** Cannot be disabled. */
  locked?: boolean;
  /** Ships with Arcanum: can be disabled (unless locked) but not removed. */
  bundled?: boolean;
}

// Session persistence types
export interface SessionOutputLine {
  text: string;
  stream: string; // "stdout" | "stderr" | "trimmed"
}

export interface SessionEntry {
  id: string;
  timestamp: string;
  tab: string; // "terminal" | "golem"
  command: string;
  output: SessionOutputLine[];
  exit_code: number;
  duration: string;
  source: string; // "manual" | "cantrip:{name}" | "golem:{action}"
  trimmed?: boolean;
}

export interface RepoSession {
  repo_path: string;
  repo_id: string;
  entries: SessionEntry[];
  active_tab?: string;
  scroll_pos?: number;
  updated_at: string;
}

export type InstalledPluginType = 'rune' | 'aspect';

export interface InstalledPlugin {
  name: string;
  type: InstalledPluginType;
  shortDescription: string;
}
