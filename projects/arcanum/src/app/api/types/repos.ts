import type { WorktreeState } from '../../lib/familiar-constants';
import type { WorktreeInfo } from './familiars';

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

export interface Repository {
  id: string;
  name: string;
  path: string;
  branch: string;
  status: 'clean' | 'uncommitted' | 'ahead' | 'behind' | 'diverged' | 'conflict' | 'unreadable';
  /** Why the repository could not be read. Its other fields then say nothing about it. */
  error?: string;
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

/** A repository's card label: `custom` is typed by the user, `suggested` by the AI CLI. */
export interface RepoLabel {
  custom: string;
  suggested: string;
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

/** What a sync of one repository came to. */
export interface SyncResult {
  /** `synced`, `unchanged`, `cleaned`, `skipped`, `failed` or `unrestored`. */
  status: string;
  detail: string;
  /** No sync ran, because the repository was being changed already. */
  busy?: boolean;
}
