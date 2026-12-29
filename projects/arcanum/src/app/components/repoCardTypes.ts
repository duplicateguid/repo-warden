import type { PRDisplayFields, PRInfo, Repository as ApiRepository } from '../api/client';

export type RepoStatus = 'clean' | 'uncommitted' | 'ahead' | 'behind' | 'diverged' | 'conflict' | 'unreadable';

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
  status: Exclude<RepoStatus, 'unreadable'> | '';
  uncommittedChanges: number;
}

export interface Repository extends Pick<ApiRepository, 'worktreeState' | 'worktreeCount' | 'error'> {
  id: string;
  name: string;
  path: string;
  branch: string;
  status: RepoStatus;
  lastCommit: string;
  lastPull: string;
  ahead: number;
  behind: number;
  uncommittedChanges: number;
  isGitHub: boolean;
  hasGolem: boolean;
  hasDocs?: boolean;
  ecosystems?: string[];
  ecosystemPaths?: Record<string, string[]>;
  headCommit?: string;
  securitySummary?: { critical: number; high: number; medium: number; low: number; negligible: number; total: number } | null;
  securityStatus?: string;
  remoteUrl: string;
  remoteProtocol: 'ssh' | 'https' | 'unknown';
  isWorktree?: boolean;
  mainRepoPath?: string;
  worktrees?: WorktreeInfo[];
  version?: string;
}

/** Total linked worktrees beyond the main one, and whether any are dirty. */
export function worktreeSummary(repo: Pick<Repository, 'worktrees'>): { count: number; dirty: number } {
  const linked = (repo.worktrees ?? []).filter((w) => !w.isMain);
  if (linked.length === 0) return { count: 0, dirty: 0 };
  const dirty = linked.filter((w) => w.uncommittedChanges > 0 || w.status === 'conflict').length;
  return { count: linked.length, dirty };
}

export interface RepoCardProps {
  repo: Repository;
  index: number;
  onAction: (repoId: string, action: string) => void;
  moveRepo: (dragIndex: number, hoverIndex: number) => void;
  onDrop?: () => void;
  isLoading?: boolean;
  isPinned?: boolean;
  isFrozen?: boolean;
  isDndEnabled?: boolean;
  syncError?: string;
  prDisplayFields?: PRDisplayFields;
  onPRLoaded?: (repoId: string, pr: PRInfo | null) => void;
  /** 1-based position in its grid. Only the Tarot style draws it. */
  ordinal?: number;
}
