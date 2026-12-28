import type { WorktreeState } from '../../lib/familiar-constants';

// Familiars: live agent sessions and the worktrees they are in. These mirror
// internal/familiar/types.go.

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

export type SessionStatus = 'busy' | 'idle' | 'waiting';

/**
 * Who made a session or worktree. A row with a session takes the session's
 * origin; a worktree without one is `claude` when it is under
 * `<repo>/.claude/worktrees`, otherwise `user`.
 */
export type Origin = 'claude-desktop' | 'claude-cli' | 'claude' | 'user' | 'unknown';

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
