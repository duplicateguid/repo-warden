import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { keepLocalRepos, useRepoWorkspace } from './useRepoWorkspace';
import type { Repository } from '../components/RepoCard';

const apiMock = vi.hoisted(() => ({
  listRepos: vi.fn(),
  getConfig: vi.fn(),
  getCantrips: vi.fn(),
  getRefreshStatus: vi.fn(),
  listRunes: vi.fn(),
  listAspects: vi.fn(),
  updateConfig: vi.fn(),
  pullRepo: vi.fn(),
  syncRepo: vi.fn(),
  switchToSSH: vi.fn(),
}));
const toastMock = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn(),
  loading: vi.fn(),
}));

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

describe('useRepoWorkspace load overtaken by an action', () => {
  const fresh = (id: string): Repository => ({ ...repo(id), lastCommit: 'def456' });
  const commits = (result: Workspace) => result.current.repositories.map((r) => r.lastCommit);
  const synced = { result: { status: 'synced', detail: 'ok' }, repo: fresh('r1') };

  /** A workspace with a load begun that has not yet answered. */
  async function withPendingLoad() {
    const hook = await loadedWorkspace();
    const load = deferred<Repository[]>();
    apiMock.listRepos.mockReturnValueOnce(load.promise);
    act(() => {
      void hook.result.current.fetchRepos();
    });
    return { ...hook, load };
  }

  beforeEach(() => {
    apiMock.pullRepo.mockResolvedValue(fresh('r1'));
    apiMock.syncRepo.mockImplementation((id: string) => Promise.resolve({ ...synced, repo: fresh(id) }));
    apiMock.switchToSSH.mockResolvedValue(fresh('r1'));
  });

  it.each(['pull', 'sync', 'switch-to-ssh'])('keeps the answer of a %s over an earlier load', async (action) => {
    const { result, load } = await withPendingLoad();

    await act(() => result.current.handleRepoAction('r1', action));
    await act(async () => load.resolve([repo('r1'), { ...repo('r2'), lastCommit: 'other' }]));

    expect(commits(result)).toEqual(['def456', 'other']);
  });

  it('keeps the answers of sync all over an earlier load', async () => {
    const { result, load } = await withPendingLoad();

    await act(() => result.current.handleGlobalAction('syncAll'));
    await act(async () => load.resolve([repo('r1'), repo('r2')]));

    expect(commits(result)).toEqual(['def456', 'def456']);
  });

  it('keeps a change made through setRepositories over an earlier load', async () => {
    const { result, load } = await withPendingLoad();

    act(() => result.current.setRepositories((prev) => prev.map((r) => (r.id === 'r1' ? fresh('r1') : r))));
    await act(async () => load.resolve([repo('r1'), repo('r2')]));

    expect(commits(result)).toEqual(['def456', 'abc123']);
  });

  it('takes a load begun after the action', async () => {
    const { result } = await loadedWorkspace();
    await act(() => result.current.handleRepoAction('r1', 'pull'));
    apiMock.listRepos.mockResolvedValueOnce([{ ...repo('r1'), lastCommit: 'later' }]);

    await act(() => result.current.fetchRepos());

    expect(commits(result)).toEqual(['later']);
  });

  it('takes an earlier load when the action failed', async () => {
    apiMock.pullRepo.mockRejectedValueOnce(new Error('offline'));
    const { result, load } = await withPendingLoad();

    await act(() => result.current.handleRepoAction('r1', 'pull'));
    await act(async () => load.resolve([fresh('r1'), repo('r2')]));

    expect(commits(result)).toEqual(['def456', 'abc123']);
  });
});

describe('keepLocalRepos', () => {
  const local = { ...repo('r1'), lastCommit: 'local' };

  it.each([
    { name: 'takes the loaded entry that is current', prev: [local], stale: false, want: 'abc123' },
    { name: 'keeps the local entry over a stale load', prev: [local], stale: true, want: 'local' },
    { name: 'takes a repository not held locally', prev: [], stale: true, want: 'abc123' },
  ])('$name', ({ prev, stale, want }) => {
    expect(keepLocalRepos(prev, [repo('r1')], () => stale)[0].lastCommit).toBe(want);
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
