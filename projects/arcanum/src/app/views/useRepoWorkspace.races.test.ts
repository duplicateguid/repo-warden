import { act, renderHook, waitFor } from '@testing-library/react';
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
  updateConfig: vi.fn(),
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
const pins = (result: Workspace) => [...result.current.pinnedIds].sort((a, b) => a.localeCompare(b));

async function loadedWorkspace() {
  const hook = renderHook(() => useRepoWorkspace(''));
  await waitFor(() => expect(hook.result.current.loading).toBe(false));
  return hook;
}

function pin(result: Workspace, id: string) {
  act(() => {
    void result.current.handleRepoAction(id, 'pin');
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.clear();
  apiMock.listRepos.mockResolvedValue([repo('r1'), repo('r2')]);
  apiMock.getConfig.mockResolvedValue({});
  apiMock.getCantrips.mockResolvedValue({});
  apiMock.getRefreshStatus.mockResolvedValue(null);
  apiMock.listRunes.mockResolvedValue({ runes: [] });
  apiMock.listAspects.mockResolvedValue({ aspects: [] });
  apiMock.updateConfig.mockResolvedValue(undefined);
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

describe('useRepoWorkspace pin saves', () => {
  it('sends one save at a time, each with the latest pins', async () => {
    const first = deferred<void>();
    apiMock.updateConfig.mockReturnValueOnce(first.promise);
    const { result } = await loadedWorkspace();

    pin(result, 'r1');
    await act(async () => {});
    pin(result, 'r2');
    await act(async () => {});
    expect(apiMock.updateConfig).toHaveBeenCalledTimes(1);
    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ pinned_repos: ['r1'] });

    await act(async () => first.resolve());
    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledTimes(2));
    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ pinned_repos: ['r1', 'r2'] });
    expect(pins(result)).toEqual(['r1', 'r2']);
  });

  it.each([
    { verb: 'pin', saved: [] as string[], after: [] as string[] },
    { verb: 'unpin', saved: ['r1'], after: ['r1'] },
  ])('reports a failed $verb and restores the saved pins', async ({ verb, saved, after }) => {
    apiMock.getConfig.mockResolvedValue({ pinned_repos: saved });
    apiMock.updateConfig.mockRejectedValueOnce(new Error('disk full'));
    const { result } = await loadedWorkspace();

    pin(result, 'r1');

    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith(`Failed to ${verb} repo: disk full`));
    expect(pins(result)).toEqual(after);
  });

  it('keeps a pin that is still saving when the repositories are reloaded', async () => {
    apiMock.getConfig.mockResolvedValue({ pinned_repos: ['r2'] });
    apiMock.updateConfig.mockReturnValue(new Promise(() => {}));
    const { result } = await loadedWorkspace();

    pin(result, 'r1');
    await act(async () => {
      await result.current.fetchRepos();
    });

    expect(pins(result)).toEqual(['r1', 'r2']);
  });
});

describe.each([
  { action: 'pin', key: 'pinned_repos', ids: (result: Workspace) => result.current.pinnedIds },
  { action: 'freeze', key: 'auto_sync_excluded_repos', ids: (result: Workspace) => result.current.frozenIds },
])('useRepoWorkspace $action list from the config', ({ action, key, ids }) => {
  it('is ignored when a save was confirmed after the load began', async () => {
    apiMock.getConfig.mockResolvedValue({ [key]: ['r2'] });
    const { result } = await loadedWorkspace();
    const repos = deferred<Repository[]>();
    apiMock.listRepos.mockReturnValueOnce(repos.promise);
    act(() => {
      void result.current.fetchRepos();
    });

    await act(() => result.current.handleRepoAction('r1', action));
    await act(async () => repos.resolve([repo('r1'), repo('r2')]));
    expect([...ids(result)]).toEqual(['r2', 'r1']);

    await act(() => result.current.handleRepoAction('r2', action));
    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ [key]: ['r1'] });
  });

  // The server sends null for a list that the config file does not have.
  it.each([{ emptied: [] }, { emptied: null }])('is loaded when it was emptied ($emptied)', async ({ emptied }) => {
    apiMock.getConfig.mockResolvedValue({ [key]: ['r1'] });
    const { result } = await loadedWorkspace();
    expect([...ids(result)]).toEqual(['r1']);

    apiMock.getConfig.mockResolvedValue({ [key]: emptied });
    await act(() => result.current.fetchRepos());
    expect([...ids(result)]).toEqual([]);
  });
});
