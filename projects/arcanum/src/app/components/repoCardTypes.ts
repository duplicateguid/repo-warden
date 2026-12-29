import type { PRDisplayFields, PRInfo, Repository as ApiRepository } from '../api/client';

export type { RepoStatus, WorktreeInfo } from '../api/client';

type OptionalOnCards = 'hasDocs' | 'headCommit' | 'isWorktree';

/** A repository as the cards take it, which need less than the API sends. */
export interface Repository extends Omit<ApiRepository, OptionalOnCards>, Partial<Pick<ApiRepository, OptionalOnCards>> {}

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
