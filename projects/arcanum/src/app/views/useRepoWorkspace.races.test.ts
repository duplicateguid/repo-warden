import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useRepoWorkspace } from './useRepoWorkspace';
import type { Repository } from '../components/RepoCard';

const apiMock = vi.hoisted(() => ({
  listRepos: vi.fn(),
  getConfig: vi.fn(),
  getCantrips: vi.fn(),
  getRefreshStatus: vi.fn(),
  listRunes: vi.fn(),
  listAspects: vi.fn(),
}));
const toastMock = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('sonner', () => ({ toast: toastMock }));
vi.mock('../hooks/useLiveRefresh', () => ({ useLiveRefresh: vi.fn() }));
vi.mock('react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react-router')>()),
  useNavigate: () => vi.fn(),
}));

interface Deferred<T> {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject: (reason: Error) => void;
}

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

const repo = (id: string): Repository => ({
  id,
  name: id,
  path: `/x/${id}`,
  branch: 'main',
  status: 'clean',
  lastCommit: 'abc123',
  lastPull: 'just now',
  ahead: 0,
  behind: 0,
  uncommittedChanges: 0,
  isGitHub: true,
  hasGolem: false,
  remoteUrl: '',
  remoteProtocol: 'ssh',
});

type Workspace = { current: ReturnType<typeof useRepoWorkspace> };

const names = (result: Workspace) => result.current.repositories.map((r) => r.id);

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.clear();
  apiMock.listRepos.mockResolvedValue([repo('r1'), repo('r2')]);
  apiMock.getConfig.mockResolvedValue({});
  apiMock.getCantrips.mockResolvedValue({});
  apiMock.getRefreshStatus.mockResolvedValue(null);
  apiMock.listRunes.mockResolvedValue({ runes: [] });
  apiMock.listAspects.mockResolvedValue({ aspects: [] });
});

describe('useRepoWorkspace overlapping repository loads', () => {
  async function twoLoads() {
    const older = deferred<Repository[]>();
    const newer = deferred<Repository[]>();
    apiMock.listRepos.mockReturnValueOnce(older.promise).mockReturnValueOnce(newer.promise);
    const hook = renderHook(() => useRepoWorkspace(''));
    act(() => {
      void hook.result.current.fetchRepos();
    });
    return { ...hook, older, newer };
  }

  it.each([
    { outcome: 'succeeds', settle: (d: Deferred<Repository[]>) => d.resolve([repo('old')]) },
    { outcome: 'fails', settle: (d: Deferred<Repository[]>) => d.reject(new Error('timeout')) },
  ])('ignores an older load that $outcome after a newer one', async ({ settle }) => {
    const { result, older, newer } = await twoLoads();

    await act(async () => newer.resolve([repo('new')]));
    await act(async () => settle(older));

    expect(names(result)).toEqual(['new']);
    expect(toastMock.error).not.toHaveBeenCalled();
  });

  it('keeps loading until the newest load has answered', async () => {
    const { result, older, newer } = await twoLoads();

    await act(async () => older.resolve([repo('old')]));
    expect(result.current.loading).toBe(true);
    expect(names(result)).toEqual([]);

    await act(async () => newer.resolve([repo('new')]));
    expect(result.current.loading).toBe(false);
    expect(names(result)).toEqual(['new']);
  });

  it('reports a failure of the newest load', async () => {
    const { result, newer } = await twoLoads();

    await act(async () => newer.reject(new Error('boom')));

    expect(result.current.loading).toBe(false);
    expect(toastMock.error).toHaveBeenCalledWith('Failed to load repositories: boom');
  });
});
