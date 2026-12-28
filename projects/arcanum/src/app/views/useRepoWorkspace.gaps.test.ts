import { act, renderHook, waitFor } from '@testing-library/react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { trackedReposKey, useRepoWorkspace } from './useRepoWorkspace';
import type { Repository } from '../components/RepoCard';

const apiMock = vi.hoisted(() => ({
  listRepos: vi.fn(),
  getConfig: vi.fn(),
  getCantrips: vi.fn(),
  getRefreshStatus: vi.fn(),
  listRunes: vi.fn(),
  listAspects: vi.fn(),
  updateConfig: vi.fn(),
  scan: vi.fn(),
  postSync: vi.fn(),
  syncRepo: vi.fn(),
}));

const toastMock = vi.hoisted(() => ({
  error: vi.fn(),
  success: vi.fn(),
  warning: vi.fn(),
  info: vi.fn(),
  loading: vi.fn(() => 'progress-id'),
  dismiss: vi.fn(),
}));

const navigateMock = vi.hoisted(() => vi.fn());
const docsContextMock = vi.hoisted(() => ({
  useDocsContext: vi.fn(() => ({ docsStatus: null, startDocs: vi.fn(), stopDocs: vi.fn() })),
}));
const liveRefreshMock = vi.hoisted(() => vi.fn());

vi.mock('../api/client', () => ({
  api: apiMock,
  RefreshStatus: undefined,
}));

vi.mock('sonner', () => ({
  toast: toastMock,
}));

vi.mock('../context/DocsContext', () => docsContextMock);

vi.mock('../hooks/useLiveRefresh', () => ({
  useLiveRefresh: liveRefreshMock,
}));

vi.mock('./repoSyncToast', () => ({
  showSyncFailures: vi.fn(),
}));

vi.mock('react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react-router')>()),
  useNavigate: () => navigateMock,
}));

if (typeof globalThis.localStorage === 'undefined') {
  const store = new Map<string, string>();
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: (k: string) => (store.has(k) ? store.get(k)! : null),
      setItem: (k: string, v: string) => store.set(k, String(v)),
      removeItem: (k: string) => store.delete(k),
      clear: () => store.clear(),
    },
  });
}

function repo(overrides: Partial<Repository> = {}): Repository {
  return {
    id: 'r1',
    name: 'repo-one',
    path: '/x/repo-one',
    branch: 'main',
    status: 'clean',
    lastCommit: 'abc123',
    lastPull: 'just now',
    ahead: 0,
    behind: 0,
    uncommittedChanges: 0,
    isGitHub: true,
    hasGolem: false,
    remoteUrl: 'git@github.com:example/repo-one.git',
    remoteProtocol: 'ssh',
    ...overrides,
  };
}

async function renderWorkspace(seed: Repository[]) {
  apiMock.listRepos.mockResolvedValue(seed);
  const rendered = renderHook(() => useRepoWorkspace(''));
  await waitFor(() => expect(rendered.result.current.repositories).toHaveLength(seed.length));
  return rendered;
}

beforeEach(() => {
  vi.clearAllMocks();
  globalThis.localStorage.clear();
  apiMock.getConfig.mockResolvedValue({});
  apiMock.getCantrips.mockResolvedValue({});
  apiMock.getRefreshStatus.mockResolvedValue(null);
  apiMock.listRunes.mockResolvedValue({ runes: [] });
  apiMock.listAspects.mockResolvedValue({ aspects: [] });
  apiMock.updateConfig.mockResolvedValue(undefined);
  apiMock.scan.mockResolvedValue({ found: 0, added: 0, removed: 0 });
  apiMock.postSync.mockResolvedValue({ status: 'ok' });
  apiMock.syncRepo.mockResolvedValue({ result: { status: 'synced', detail: 'ok' }, repo: repo() });
  docsContextMock.useDocsContext.mockReturnValue({ docsStatus: null, startDocs: vi.fn(), stopDocs: vi.fn() });
});

describe('useRepoWorkspace reorder gaps', () => {
  it('moves repositories and persists the manual order only after manual-sort drops', async () => {
    // Config entries carry ecosystem metadata the Repository view model lacks.
    apiMock.getConfig.mockResolvedValue({
      repos: [
        { path: '/x/repo-one', ecosystems: ['go'] },
        { path: '/x/repo-two', ecosystems: ['node'], ecosystemPaths: { node: ['pkg'] } },
        { path: '/x/repo-three' },
        { path: '/x/repo-gone', ecosystems: ['rust'] },
      ],
    });

    const rendered = await renderWorkspace([
      repo(),
      repo({ id: 'r2', name: 'repo-two', path: '/x/repo-two' }),
      repo({ id: 'r3', name: 'repo-three', path: '/x/repo-three' }),
    ]);

    act(() => {
      rendered.result.current.onDropRepo();
    });
    expect(apiMock.updateConfig).not.toHaveBeenCalled();

    act(() => {
      rendered.result.current.setSortMode('manual');
    });

    act(() => {
      rendered.result.current.moveRepo(0, 2);
    });
    expect(rendered.result.current.repositories.map((r) => r.id)).toEqual(['r2', 'r3', 'r1']);

    await act(async () => {
      rendered.result.current.onDropRepo();
    });

    // Reordering must not flatten entries to bare paths: the server accepts a
    // bare string but that branch sets only Path, silently discarding the
    // ecosystem metadata. Entries the view can't see are preserved too.
    expect(apiMock.updateConfig).toHaveBeenCalledWith({
      repos: [
        { path: '/x/repo-two', ecosystems: ['node'], ecosystemPaths: { node: ['pkg'] } },
        { path: '/x/repo-three' },
        { path: '/x/repo-one', ecosystems: ['go'] },
        { path: '/x/repo-gone', ecosystems: ['rust'] },
      ],
    });
  });

  it('falls back to a bare entry for a repo the config has never seen', async () => {
    apiMock.getConfig.mockResolvedValue({ repos: [] });
    const rendered = await renderWorkspace([repo()]);

    act(() => {
      rendered.result.current.setSortMode('manual');
    });
    await act(async () => {
      rendered.result.current.onDropRepo();
    });

    expect(apiMock.updateConfig).toHaveBeenCalledWith({ repos: [{ path: '/x/repo-one' }] });
  });
});

describe('useRepoWorkspace global actions', () => {
  it('scans for repos and refetches on success', async () => {
    apiMock.scan.mockResolvedValue({ found: 3, added: 1, removed: 0 });
    const rendered = await renderWorkspace([repo()]);
    apiMock.listRepos.mockResolvedValue([repo(), repo({ id: 'r2', name: 'repo-two', path: '/x/repo-two' })]);

    await act(async () => {
      await rendered.result.current.handleGlobalAction('scan');
    });

    expect(apiMock.scan).toHaveBeenCalledTimes(1);
    expect(toastMock.success).toHaveBeenCalledWith('Found 3 repos (1 new, 0 removed)');
    await waitFor(() => expect(rendered.result.current.repositories).toHaveLength(2));
  });

  it('warns about registered scan roots that no longer exist', async () => {
    apiMock.scan.mockResolvedValue({ found: 1, added: 0, removed: 0, missing: ['/home/Git/typo'] });
    const rendered = await renderWorkspace([repo()]);

    await act(async () => {
      await rendered.result.current.handleGlobalAction('scan');
    });

    expect(toastMock.warning).toHaveBeenCalledWith('Skipped scan root that no longer exists: /home/Git/typo');
  });

  it('pluralises the warning for several missing scan roots', async () => {
    apiMock.scan.mockResolvedValue({ found: 0, added: 0, removed: 0, missing: ['/a', '/b'] });
    const rendered = await renderWorkspace([repo()]);

    await act(async () => {
      await rendered.result.current.handleGlobalAction('scan');
    });

    expect(toastMock.warning).toHaveBeenCalledWith('Skipped scan roots that no longer exist: /a, /b');
  });

  it('surfaces a toast when a scan fails', async () => {
    apiMock.scan.mockRejectedValue(new Error('boom'));
    const rendered = await renderWorkspace([repo()]);

    await act(async () => {
      await rendered.result.current.handleGlobalAction('scan');
    });

    expect(toastMock.error).toHaveBeenCalledWith('Scan failed: boom');
  });

  it('routes the syncAll action through the sync-all path', async () => {
    const rendered = await renderWorkspace([repo()]);

    await act(async () => {
      await rendered.result.current.handleGlobalAction('syncAll');
    });

    expect(apiMock.syncRepo).toHaveBeenCalledWith('r1');
    expect(apiMock.postSync).toHaveBeenCalled();
  });

  it.each(['failed', 'unrestored'])('records failures and surfaces the failure toast when a repo sync ends %s', async (status) => {
    apiMock.syncRepo.mockImplementation((id: string) => {
      if (id === 'r2') return Promise.reject(new Error('sync exploded'));
      return Promise.resolve({ result: { status, detail: 'conflict' }, repo: repo() });
    });
    const rendered = await renderWorkspace([
      repo(),
      repo({ id: 'r2', name: 'repo-two', path: '/x/repo-two' }),
    ]);

    await act(async () => {
      await rendered.result.current.handleGlobalAction('syncAll');
    });

    expect(toastMock.warning).toHaveBeenCalled();
    // The rejected repo and the failed-status repo both land in syncErrors.
    await waitFor(() => expect(rendered.result.current.syncErrors.size).toBe(2));
    expect(apiMock.postSync).toHaveBeenCalledWith([]);
  });

  it('ignores unknown global actions', async () => {
    const rendered = await renderWorkspace([repo()]);

    await act(async () => {
      await rendered.result.current.handleGlobalAction('nope');
    });

    expect(apiMock.scan).not.toHaveBeenCalled();
    expect(apiMock.syncRepo).not.toHaveBeenCalled();
  });
});

describe('trackedReposKey', () => {
  it('is order-insensitive and tolerates a missing list', () => {
    expect(trackedReposKey([{ path: '/b' }, { path: '/a' }])).toBe(trackedReposKey([{ path: '/a' }, { path: '/b' }]));
    expect(trackedReposKey(undefined)).toBe('');
    expect(trackedReposKey([{ path: '/a' }])).not.toBe(trackedReposKey([{ path: '/a' }, { path: '/b' }]));
  });
});

describe('useRepoWorkspace external repo changes', () => {
  it('refetches repos when the tracked set changes outside the UI', async () => {
    apiMock.getConfig.mockResolvedValue({ repos: [{ path: '/x/repo-one' }] });
    const rendered = await renderWorkspace([repo()]);
    const listCalls = apiMock.listRepos.mock.calls.length;

    // Returning to the tab with nothing changed must not re-run git status.
    await act(async () => {
      globalThis.dispatchEvent(new Event('focus'));
    });
    expect(apiMock.listRepos).toHaveBeenCalledTimes(listCalls);

    // `arc scan` in a terminal adds a repo behind the UI's back.
    apiMock.getConfig.mockResolvedValue({ repos: [{ path: '/x/repo-one' }, { path: '/x/repo-two' }] });
    apiMock.listRepos.mockResolvedValue([repo(), repo({ id: 'r2', name: 'repo-two', path: '/x/repo-two' })]);
    await act(async () => {
      globalThis.dispatchEvent(new Event('focus'));
    });

    await waitFor(() => expect(rendered.result.current.repositories).toHaveLength(2));
  });

  it('ignores a failed config check', async () => {
    const rendered = await renderWorkspace([repo()]);
    const listCalls = apiMock.listRepos.mock.calls.length;
    apiMock.getConfig.mockRejectedValue(new Error('offline'));

    await act(async () => {
      globalThis.dispatchEvent(new Event('focus'));
    });

    expect(apiMock.listRepos).toHaveBeenCalledTimes(listCalls);
    expect(rendered.result.current.repositories).toHaveLength(1);
  });
});
