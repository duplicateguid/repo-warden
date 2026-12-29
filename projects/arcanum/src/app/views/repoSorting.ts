import type { Repository, RepoStatus } from '../components/RepoCard';

export type SortMode =
  | 'attention'
  | 'name'
  | 'name-desc'
  | 'status'
  | 'uncommitted'
  | 'behind'
  | 'manual';

export type StatusFilter = RepoStatus | 'all' | 'needs-attention' | 'pending-prs';

export type FilterKey =
  | 'all'
  | 'needs-attention'
  | 'pending-prs'
  | 'clean'
  | 'uncommitted';

export const STATUS_SCORE: Record<string, number> = {
  conflict: 100,
  unreadable: 90,
  diverged: 80,
  uncommitted: 60,
  behind: 40,
  ahead: 20,
  missing: 10,
  clean: 0,
};

/** Puts a repository that cannot be synced above any other. */
const BLOCKED_SCORE = 1_000_000;

export function attentionScore(repo: Repository, syncErrors?: Map<string, string>): number {
  const hasSyncError = syncErrors?.has(repo.id) ? 90 : 0;
  const blocked = repo.syncBlocked ? BLOCKED_SCORE : 0;
  return blocked + hasSyncError + (STATUS_SCORE[repo.status] ?? 0) + repo.uncommittedChanges * 0.1 + repo.behind * 0.01;
}
