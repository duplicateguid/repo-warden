import { useCallback, useMemo } from 'react';
import type { Repository } from '../components/RepoCard';
import { type SortMode, type StatusFilter, type FilterKey, STATUS_SCORE, attentionScore } from './repoSorting';

interface RepoListInputs {
  repositories: Repository[];
  searchQuery: string;
  statusFilter: StatusFilter;
  sortMode: SortMode;
  pinnedIds: Set<string>;
  syncErrors: Map<string, string>;
  reposWithPR: Set<string>;
}

/** The repository list as shown: filtered, sorted, pinned first, with a count per status filter. */
export function useRepoListView({
  repositories,
  searchQuery,
  statusFilter,
  sortMode,
  pinnedIds,
  syncErrors,
  reposWithPR,
}: RepoListInputs) {
  const needsAttention = useCallback((repo: Repository) => {
    return repo.status === 'conflict' || repo.status === 'diverged' || repo.status === 'unreadable' ||
           repo.status === 'missing' || !!repo.syncBlocked || syncErrors.has(repo.id);
  }, [syncErrors]);

  const sortedAndFilteredRepos = useMemo(() => {
    const filtered = repositories.filter(repo => {
      const matchesSearch = repo.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
                           repo.path.toLowerCase().includes(searchQuery.toLowerCase()) ||
                           repo.branch.toLowerCase().includes(searchQuery.toLowerCase());
      let matchesStatus: boolean;
      if (statusFilter === 'all') {
        matchesStatus = true;
      } else if (statusFilter === 'needs-attention') {
        matchesStatus = needsAttention(repo);
      } else if (statusFilter === 'pending-prs') {
        matchesStatus = reposWithPR.has(repo.id);
      } else {
        matchesStatus = repo.status === statusFilter;
      }
      return matchesSearch && matchesStatus;
    });

    if (sortMode === 'manual') {
      const pinned = filtered.filter(r => pinnedIds.has(r.id));
      const unpinned = filtered.filter(r => !pinnedIds.has(r.id));
      return [...pinned, ...unpinned];
    }

    const sorted = [...filtered].sort((a, b) => {
      switch (sortMode) {
        case 'attention':
          return attentionScore(b, syncErrors) - attentionScore(a, syncErrors) || a.name.localeCompare(b.name);
        case 'name':
          return a.name.localeCompare(b.name);
        case 'name-desc':
          return b.name.localeCompare(a.name);
        case 'status':
          return (STATUS_SCORE[b.status] ?? 0) - (STATUS_SCORE[a.status] ?? 0) || a.name.localeCompare(b.name);
        case 'uncommitted':
          return b.uncommittedChanges - a.uncommittedChanges || a.name.localeCompare(b.name);
        case 'behind':
          return b.behind - a.behind || a.name.localeCompare(b.name);
        default:
          return 0;
      }
    });

    const pinned = sorted.filter(r => pinnedIds.has(r.id));
    const unpinned = sorted.filter(r => !pinnedIds.has(r.id));
    return [...pinned, ...unpinned];
  }, [repositories, searchQuery, statusFilter, sortMode, pinnedIds, syncErrors, needsAttention, reposWithPR]);

  const pinnedRepos = useMemo(
    () => sortedAndFilteredRepos.filter(r => pinnedIds.has(r.id)),
    [sortedAndFilteredRepos, pinnedIds],
  );
  const unpinnedRepos = useMemo(
    () => sortedAndFilteredRepos.filter(r => !pinnedIds.has(r.id)),
    [sortedAndFilteredRepos, pinnedIds],
  );

  const statusCounts = useMemo(() => {
    const counts: Record<FilterKey, number> = {
      'all': repositories.length,
      'needs-attention': 0,
      'pending-prs': reposWithPR.size,
      'clean': 0,
      'uncommitted': 0,
    };
    repositories.forEach(repo => {
      const status = repo.status as string;
      if (status in counts) (counts as Record<string, number>)[status]++;
      if (needsAttention(repo)) counts['needs-attention']++;
    });
    return counts;
  }, [repositories, reposWithPR, needsAttention]);

  return { sortedAndFilteredRepos, pinnedRepos, unpinnedRepos, statusCounts };
}
