import { renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { Repository, RepoStatus } from '../components/RepoCard';
import { useRepoListView } from './useRepoListView';
import type { StatusFilter } from './repoSorting';

function repo(name: string, status: RepoStatus): Repository {
  return {
    id: name, name, path: `/repos/${name}`, branch: 'main', status, lastCommit: '', lastPull: '',
    ahead: 0, behind: 0, uncommittedChanges: 0, isGitHub: false, hasGolem: false, remoteUrl: '', remoteProtocol: 'ssh',
  };
}

function view(statusFilter: StatusFilter) {
  const repositories = [repo('a-clean', 'clean'), repo('b-diverged', 'diverged'), repo('c-unreadable', 'unreadable')];
  return renderHook(() => useRepoListView({
    repositories, statusFilter, searchQuery: '', sortMode: 'attention',
    pinnedIds: new Set(), syncErrors: new Map(), reposWithPR: new Set(),
  })).result.current;
}

describe('useRepoListView with a blocked repository', () => {
  const blocked: Repository = {
    ...repo('z-blocked', 'clean'),
    syncBlocked: { reason: 'hidden', branch: 'main', detail: '', files: ['a'], fileCount: 1, since: '2026-01-01T00:00:00Z' },
  };
  const conflict = { ...repo('a-conflict', 'conflict'), uncommittedChanges: 5000 };
  const list = (statusFilter: StatusFilter) => renderHook(() => useRepoListView({
    repositories: [conflict, repo('b-clean', 'clean'), blocked], statusFilter, searchQuery: '', sortMode: 'attention',
    pinnedIds: new Set(), syncErrors: new Map([['a-conflict', 'boom']]), reposWithPR: new Set(),
  })).result.current;

  it('puts it first, above a conflict that also failed to sync', () => {
    expect(list('all').sortedAndFilteredRepos.map((r) => r.name)).toEqual(['z-blocked', 'a-conflict', 'b-clean']);
  });

  it('counts and shows it as needing attention', () => {
    expect(list('all').statusCounts['needs-attention']).toBe(2);
    expect(list('needs-attention').sortedAndFilteredRepos.map((r) => r.name)).toEqual(['z-blocked', 'a-conflict']);
  });
});

describe('useRepoListView with a repository that cannot be read', () => {
  it('counts it as needing attention and not as clean', () => {
    expect(view('all').statusCounts).toMatchObject({ all: 3, clean: 1, 'needs-attention': 2 });
  });

  it.each<[StatusFilter, string[]]>([
    ['all', ['c-unreadable', 'b-diverged', 'a-clean']],
    ['needs-attention', ['c-unreadable', 'b-diverged']],
    ['clean', ['a-clean']],
  ])('filter %s shows %j', (filter, names) => {
    expect(view(filter).sortedAndFilteredRepos.map((r) => r.name)).toEqual(names);
  });
});
