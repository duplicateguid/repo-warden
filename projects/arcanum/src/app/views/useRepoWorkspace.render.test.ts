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
  pullRepo: vi.fn(),
  openTerminal: vi.fn(),
  syncRepo: vi.fn(),
  switchToSSH: vi.fn(),
  updateConfig: vi.fn(),
  scan: vi.fn(),
}));

const toastMock = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
  warning: vi.fn(),
  loading: vi.fn(() => 'toast-id'),
}));

const navigateMock = vi.hoisted(() => vi.fn());
const docsContextMock = vi.hoisted(() => ({
  useDocsContext: vi.fn(() => ({ docsStatus: null, startDocs: vi.fn(), stopDocs: vi.fn() })),
}));
const liveRefreshMock = vi.hoisted(() => vi.fn());
const showSyncFailuresMock = vi.hoisted(() => vi.fn());
const showSyncBlockedMock = vi.hoisted(() => vi.fn());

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
  showSyncBlocked: showSyncBlockedMock,
  showSyncFailures: showSyncFailuresMock,
}));

vi.mock('react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react-router')>()),
  useNavigate: () => navigateMock,
}));

// jsdom in this project doesn't expose localStorage by default; the hook reads
// it during render for dashboard preferences, so provide a minimal stub.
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

function updatedRepo(overrides: Partial<Repository> = {}): Repository {
  return repo({ lastCommit: 'def456', status: 'behind', behind: 2, ...overrides });
}

async function renderWorkspace(seed: Repository[] = [repo()]) {
  apiMock.listRepos.mockResolvedValue(seed);
  const rendered = renderHook(() => useRepoWorkspace(''));
  await waitFor(() => expect(rendered.result.current.repositories.length).toBeGreaterThan(0));
  return rendered;
}

async function runAction(rendered: Awaited<ReturnType<typeof renderWorkspace>>, action: string) {
  await act(async () => {
    await rendered.result.current.handleRepoAction('r1', action);
  });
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
  docsContextMock.useDocsContext.mockReturnValue({ docsStatus: null, startDocs: vi.fn(), stopDocs: vi.fn() });
});

describe('useRepoWorkspace render actions', () => {
  it('polls refresh status every 30s but skips while hidden and refetches on show', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
    try {
      apiMock.listRepos.mockResolvedValue([repo()]);
      renderHook(() => useRepoWorkspace(''));
      await act(async () => {
        await Promise.resolve();
      });
      expect(apiMock.getRefreshStatus).toHaveBeenCalledTimes(1);

      await act(async () => {
        vi.advanceTimersByTime(30_000);
      });
      expect(apiMock.getRefreshStatus).toHaveBeenCalledTimes(2);

      visibility.mockReturnValue('hidden');
      await act(async () => {
        vi.advanceTimersByTime(120_000);
      });
      expect(apiMock.getRefreshStatus).toHaveBeenCalledTimes(2);

      visibility.mockReturnValue('visible');
      await act(async () => {
        document.dispatchEvent(new Event('visibilitychange'));
      });
      expect(apiMock.getRefreshStatus).toHaveBeenCalledTimes(3);
    } finally {
      visibility.mockRestore();
      vi.useRealTimers();
    }
  });

  it('loads repositories, config, plugins, refresh status, and live refresh on mount', async () => {
    const seeded = [repo(), repo({ id: 'r2', name: 'repo-two', path: '/x/repo-two' })];

    const rendered = await renderWorkspace(seeded);

    expect(rendered.result.current.repositories).toHaveLength(2);
    expect(apiMock.listRepos).toHaveBeenCalledTimes(1);
    expect(apiMock.getConfig).toHaveBeenCalledTimes(1);
    expect(apiMock.getCantrips).toHaveBeenCalledTimes(1);
    expect(apiMock.getRefreshStatus).toHaveBeenCalledTimes(1);
    expect(apiMock.listRunes).toHaveBeenCalledTimes(1);
    expect(apiMock.listAspects).toHaveBeenCalledTimes(1);
    expect(liveRefreshMock).toHaveBeenCalledWith(
      [
        'refresh.complete', 'refresh.ecosystem.complete', 'security.scan.complete', 'security.scan.failed',
        'refresh.rebase.handed_over', 'refresh.rebase.resolved', 'refresh.rebase.rolled_back',
      ],
      expect.any(Function),
      { debounceMs: 800, visibilityGated: true },
    );
  });

  it.each([
    ['terminal', 'openTerminal', 'Opened a ghostty window'],
  ] as const)('runs the %s success action', async (action, method, message) => {
    apiMock[method].mockResolvedValue({ method: 'terminal-emulator', terminal: 'ghostty' });
    const rendered = await renderWorkspace();

    await runAction(rendered, action);

    expect(apiMock[method]).toHaveBeenCalledWith('r1');
    expect(toastMock.success).toHaveBeenCalledWith(message);
  });

  it.each([
    ['terminal', 'openTerminal', 'Failed to open terminal: boom'],
  ] as const)('reports the %s error action', async (action, method, message) => {
    apiMock[method].mockRejectedValue(new Error('boom'));
    const rendered = await renderWorkspace();

    await runAction(rendered, action);

    expect(apiMock[method]).toHaveBeenCalledWith('r1');
    expect(toastMock.error).toHaveBeenCalledWith(message);
  });

  it('pulls a repo, replaces it in state, and shows a success toast', async () => {
    apiMock.pullRepo.mockResolvedValue(updatedRepo({ status: 'clean', behind: 0 }));
    const rendered = await renderWorkspace([repo({ status: 'behind', behind: 1 })]);

    await runAction(rendered, 'pull');

    expect(apiMock.pullRepo).toHaveBeenCalledWith('r1');
    expect(rendered.result.current.repositories[0].lastCommit).toBe('def456');
    expect(toastMock.success).toHaveBeenCalledWith('Pulled repo-one');
  });

  it('reports pull errors', async () => {
    apiMock.pullRepo.mockRejectedValue(new Error('boom'));
    const rendered = await renderWorkspace();

    await runAction(rendered, 'pull');

    expect(apiMock.pullRepo).toHaveBeenCalledWith('r1');
    expect(toastMock.error).toHaveBeenCalledWith('Failed to pull repo-one: boom');
  });

  it.each([
    ['synced', 'toast.success', 'Synced repo-one: rebased and pushed'],
    ['unchanged', 'toast.success', 'repo-one: up to date'],
    ['cleaned', 'toast.success', 'repo-one: merged branch removed'],
    ['skipped', 'toast.info', 'repo-one: no upstream'],
    ['failed', 'toast.error', 'repo-one: merge conflict'],
  ] as const)('reports a %s sync result', async (status, toastKind, message) => {
    const detailByStatus = {
      synced: 'rebased and pushed',
      unchanged: 'up to date',
      cleaned: 'merged branch removed',
      skipped: 'no upstream',
      failed: 'merge conflict',
    } as const;
    const detail = detailByStatus[status];
    apiMock.syncRepo.mockResolvedValue({ result: { status, detail }, repo: updatedRepo({ status: 'clean' }) });
    const rendered = await renderWorkspace();

    await runAction(rendered, 'sync');

    expect(apiMock.syncRepo).toHaveBeenCalledWith('r1', { retryRebase: true });
    expect(rendered.result.current.repositories[0].lastCommit).toBe('def456');
    if (toastKind === 'toast.info') {
      expect(toastMock.info).toHaveBeenCalledWith(message);
    } else if (toastKind === 'toast.error') {
      expect(toastMock.error).toHaveBeenCalledWith(message, { duration: Infinity });
      expect(rendered.result.current.syncErrors.get('r1')).toBe(detail);
    } else {
      expect(toastMock.success).toHaveBeenCalledWith(message);
    }
  });

  it('reports sync exceptions and records the sync error', async () => {
    apiMock.syncRepo.mockRejectedValue(new Error('boom'));
    const rendered = await renderWorkspace();

    await runAction(rendered, 'sync');

    expect(apiMock.syncRepo).toHaveBeenCalledWith('r1', { retryRebase: true });
    expect(rendered.result.current.syncErrors.get('r1')).toBe('boom');
    expect(toastMock.error).toHaveBeenCalledWith('Failed to sync repo-one: boom', { duration: Infinity });
  });

  it.each([
    { name: 'a busy skip of one repo keeps', global: false, busy: true, want: 'a stash has your changes' },
    { name: 'a busy skip on Sync All keeps', global: true, busy: true, want: 'a stash has your changes' },
    { name: 'a skip that did run clears', global: false, busy: false, want: undefined },
    { name: 'a skip on Sync All that did run clears', global: true, busy: false, want: undefined },
  ])('$name the earlier sync error', async ({ global, busy, want }) => {
    apiMock.syncRepo
      .mockResolvedValueOnce({ result: { status: 'failed', detail: 'a stash has your changes' }, repo: undefined })
      .mockResolvedValueOnce({ result: { status: 'skipped', detail: 'skipped', busy }, repo: undefined });
    const rendered = await renderWorkspace();
    await runAction(rendered, 'sync');

    if (global) {
      await act(async () => { await rendered.result.current.handleGlobalAction('syncAll'); });
    } else {
      await runAction(rendered, 'sync');
    }

    expect(apiMock.syncRepo).toHaveBeenCalledTimes(2);
    expect(rendered.result.current.syncErrors.get('r1')).toBe(want);
  });

  const BLOCK = { reason: 'uncommitted' as const, branch: 'main', detail: 'why', files: ['a.ts', 'b.ts', 'c.ts', 'd.ts'], fileCount: 5, since: '2026-01-01T00:00:00Z' };

  it('names the files of a blocked sync, leaves syncErrors alone, and clears after a sync that succeeds', async () => {
    apiMock.syncRepo
      .mockResolvedValueOnce({ result: { status: 'blocked', detail: 'why', blocked: BLOCK }, repo: updatedRepo({ syncBlocked: BLOCK }) })
      .mockResolvedValueOnce({ result: { status: 'synced', detail: 'ok' }, repo: updatedRepo({ status: 'clean' }) });
    const rendered = await renderWorkspace();

    await runAction(rendered, 'sync');

    expect(toastMock.error).toHaveBeenCalledWith("Can't sync repo-one: 5 uncommitted changes: a.ts, b.ts, c.ts and 2 more", {
      description: 'Commit or discard, then sync', duration: 15_000,
    });
    expect(rendered.result.current.syncErrors.size).toBe(0);
    expect(rendered.result.current.repositories[0].syncBlocked).toEqual(BLOCK);
    expect(rendered.result.current.statusCounts['needs-attention']).toBe(1);

    await runAction(rendered, 'sync');
    expect(rendered.result.current.repositories[0].syncBlocked).toBeUndefined();
    expect(rendered.result.current.statusCounts['needs-attention']).toBe(0);
  });

  it('falls back to the detail of a blocked sync that does not say more', async () => {
    apiMock.syncRepo.mockResolvedValue({ result: { status: 'blocked', detail: 'why' }, repo: undefined });
    const rendered = await renderWorkspace();
    await runAction(rendered, 'sync');
    expect(toastMock.error).toHaveBeenCalledWith("Can't sync repo-one: why", { description: undefined, duration: 15_000 });
  });

  it('knows a blocked repository after a reload, from the list alone', async () => {
    const rendered = await renderWorkspace([repo({ syncBlocked: BLOCK })]);
    expect(rendered.result.current.repositories[0].syncBlocked).toEqual(BLOCK);
    expect(rendered.result.current.statusCounts['needs-attention']).toBe(1);
    expect(rendered.result.current.syncErrors.size).toBe(0);
  });

  it('lists blocked repositories apart from failures on Sync All', async () => {
    apiMock.syncRepo.mockImplementation((id: string) => Promise.resolve(id === 'r1'
      ? { result: { status: 'blocked', detail: 'why', blocked: BLOCK }, repo: undefined }
      : { result: { status: 'odd', detail: 'broken' }, repo: undefined }));
    const rendered = await renderWorkspace([repo(), repo({ id: 'r2', name: 'repo-two', path: '/x/r2' })]);

    await act(async () => { await rendered.result.current.handleGlobalAction('syncAll'); });

    expect(toastMock.warning).toHaveBeenCalledWith('Sync complete: 1 blocked, 1 failed', { id: 'toast-id' });
    expect(showSyncBlockedMock).toHaveBeenCalledExactlyOnceWith([{ name: 'repo-one', detail: '5 uncommitted changes: a.ts, b.ts, c.ts and 2 more' }]);
    expect(showSyncFailuresMock).toHaveBeenCalledExactlyOnceWith([{ name: 'repo-two', detail: 'broken' }]);
    expect([...rendered.result.current.syncErrors]).toEqual([['r2', 'broken']]);
  });

  it('switches a repo to SSH, replaces it in state, and shows a success toast', async () => {
    apiMock.switchToSSH.mockResolvedValue(updatedRepo({ remoteProtocol: 'ssh' }));
    const rendered = await renderWorkspace([repo({ remoteProtocol: 'https' })]);

    await runAction(rendered, 'switch-to-ssh');

    expect(apiMock.switchToSSH).toHaveBeenCalledWith('r1');
    expect(rendered.result.current.repositories[0].remoteProtocol).toBe('ssh');
    expect(toastMock.success).toHaveBeenCalledWith('Switched repo-one to SSH');
  });

  it('reports switch-to-ssh errors', async () => {
    apiMock.switchToSSH.mockRejectedValue(new Error('boom'));
    const rendered = await renderWorkspace([repo({ remoteProtocol: 'https' })]);

    await runAction(rendered, 'switch-to-ssh');

    expect(apiMock.switchToSSH).toHaveBeenCalledWith('r1');
    expect(toastMock.error).toHaveBeenCalledWith('Failed to switch repo-one to SSH: boom');
  });

  it('pins and unpins a repo while persisting config', async () => {
    const rendered = await renderWorkspace();

    await runAction(rendered, 'pin');
    expect(rendered.result.current.pinnedIds.has('r1')).toBe(true);
    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ pinned_repos: ['r1'] });

    await runAction(rendered, 'pin');
    expect(rendered.result.current.pinnedIds.has('r1')).toBe(false);
    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ pinned_repos: [] });
  });

  it('freezes and unfreezes a repo while persisting config', async () => {
    const rendered = await renderWorkspace();

    await runAction(rendered, 'freeze');
    expect(rendered.result.current.frozenIds.has('r1')).toBe(true);
    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ auto_sync_excluded_repos: ['r1'] });

    await runAction(rendered, 'freeze');
    expect(rendered.result.current.frozenIds.has('r1')).toBe(false);
    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ auto_sync_excluded_repos: [] });
  });

  it('reverts the freeze toggle and shows an error when saving fails', async () => {
    apiMock.updateConfig.mockRejectedValueOnce(new Error('network down'));
    const rendered = await renderWorkspace();

    await runAction(rendered, 'freeze');

    expect(rendered.result.current.frozenIds.has('r1')).toBe(false);
    expect(toastMock.error).toHaveBeenCalledWith('Failed to freeze repo: network down');
  });

  it('reverts only the failed repo when another toggle happened meanwhile', async () => {
    let rejectFirst: (e: Error) => void = () => {};
    apiMock.updateConfig.mockImplementationOnce(() => new Promise((_, rej) => { rejectFirst = rej; }));
    const rendered = await renderWorkspace([repo(), repo({ id: 'r2', name: 'repo-two', path: '/x/r2' })]);

    let first: Promise<void> = Promise.resolve();
    act(() => { first = rendered.result.current.handleRepoAction('r1', 'freeze'); });
    await act(async () => { await rendered.result.current.handleRepoAction('r2', 'freeze'); });
    await act(async () => { rejectFirst(new Error('401')); await first; });

    expect([...rendered.result.current.frozenIds]).toEqual(['r2']);
  });

  it('applies reversed-completion saves in order so the last write wins', async () => {
    const resolvers: Array<() => void> = [];
    apiMock.updateConfig.mockImplementation(() => new Promise<void>(res => { resolvers.push(res); }));
    const rendered = await renderWorkspace([repo(), repo({ id: 'r2', name: 'repo-two', path: '/x/r2' })]);

    await act(async () => {
      void rendered.result.current.handleRepoAction('r1', 'freeze');
      void rendered.result.current.handleRepoAction('r2', 'freeze');
    });
    expect(apiMock.updateConfig).toHaveBeenCalledTimes(1);
    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ auto_sync_excluded_repos: ['r1', 'r2'] });

    await act(async () => { resolvers[0](); });
    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledTimes(2));
    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ auto_sync_excluded_repos: ['r1', 'r2'] });
    await act(async () => { resolvers[1](); });

    expect([...rendered.result.current.frozenIds].sort()).toEqual(['r1', 'r2']);
    expect(toastMock.error).not.toHaveBeenCalled();
  });

  it('reconciles a failed unfreeze with a later successful freeze', async () => {
    apiMock.getConfig.mockResolvedValue({ auto_sync_excluded_repos: ['r1'] });
    apiMock.updateConfig.mockRejectedValueOnce(new Error('boom'));
    const rendered = await renderWorkspace([repo(), repo({ id: 'r2', name: 'repo-two', path: '/x/r2' })]);
    await waitFor(() => expect(rendered.result.current.frozenIds.has('r1')).toBe(true));

    await act(async () => {
      void rendered.result.current.handleRepoAction('r1', 'freeze');
      void rendered.result.current.handleRepoAction('r2', 'freeze');
    });

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledTimes(2));
    expect(apiMock.updateConfig).toHaveBeenNthCalledWith(1, { auto_sync_excluded_repos: ['r2'] });
    expect(apiMock.updateConfig).toHaveBeenLastCalledWith({ auto_sync_excluded_repos: ['r1', 'r2'] });
    expect([...rendered.result.current.frozenIds].sort()).toEqual(['r1', 'r2']);
    expect(toastMock.error).toHaveBeenCalledWith('Failed to unfreeze repo: boom');
  });

  it('skips frozen repos on dashboard Sync All and counts them as skipped', async () => {
    apiMock.getConfig.mockResolvedValue({ auto_sync_excluded_repos: ['r1'] });
    apiMock.syncRepo.mockResolvedValue({ result: { status: 'synced', detail: 'ok' }, repo: undefined });
    const rendered = await renderWorkspace([repo(), repo({ id: 'r2', name: 'repo-two', path: '/x/r2' })]);
    await waitFor(() => expect(rendered.result.current.frozenIds.has('r1')).toBe(true));

    await act(async () => { await rendered.result.current.handleGlobalAction('syncAll'); });

    expect(apiMock.syncRepo).toHaveBeenCalledTimes(1);
    expect(apiMock.syncRepo).toHaveBeenCalledWith('r2');
    expect(toastMock.success).toHaveBeenCalledWith('Sync complete: 1 synced, 1 skipped', { id: 'toast-id' });
  });

  it('counts what each repository came to on dashboard Sync All', async () => {
    const statuses = ['synced', 'cleaned', 'unchanged', 'unchanged', 'skipped'];
    apiMock.syncRepo.mockImplementation((id: string) =>
      Promise.resolve({ result: { status: statuses[Number(id)], detail: 'ok' }, repo: undefined }));
    const rendered = await renderWorkspace(statuses.map((_, i) => repo({ id: String(i), name: `repo-${i}`, path: `/x/${i}` })));

    await act(async () => { await rendered.result.current.handleGlobalAction('syncAll'); });

    expect(toastMock.success).toHaveBeenCalledWith('Sync complete: 1 synced, 1 cleaned, 2 unchanged, 1 skipped', { id: 'toast-id' });
    expect(rendered.result.current.syncErrors.size).toBe(0);
  });

  it.each([
    ['detail', '/repo/r1'],
    ['security', '/repo/r1?tab=security'],
  ] as const)('navigates for %s actions', async (action, path) => {
    const rendered = await renderWorkspace();

    await runAction(rendered, action);

    expect(navigateMock).toHaveBeenCalledWith(path);
  });

  it('opens the amend dialog for amend actions', async () => {
    const rendered = await renderWorkspace([repo({ branch: 'feature', ahead: 1 })]);

    await runAction(rendered, 'amend');

    expect(rendered.result.current.amendDialogOpen).toBe(true);
    expect(rendered.result.current.amendRepo?.id).toBe('r1');
  });

  it('ignores unknown actions and missing repos', async () => {
    const rendered = await renderWorkspace();

    await runAction(rendered, 'unknown');
    await act(async () => {
      await rendered.result.current.handleRepoAction('missing', 'pull');
    });

    expect(apiMock.pullRepo).not.toHaveBeenCalled();
    expect(toastMock.success).not.toHaveBeenCalled();
    expect(toastMock.error).not.toHaveBeenCalled();
  });
});

describe('useRepoWorkspace aspects', () => {
  it.each([
    { what: 'listed', list: () => Promise.resolve({ aspects: [] }), listed: true },
    { what: 'not listed', list: () => Promise.reject(new Error('down')), listed: false },
  ])('says whether the aspects are $what', async ({ list, listed }) => {
    apiMock.listAspects.mockImplementation(list);
    const rendered = await renderWorkspace();

    await waitFor(() => expect(apiMock.listAspects).toHaveBeenCalled());
    await act(async () => {
      await rendered.result.current.fetchPlugins();
    });
    expect(rendered.result.current.aspectsListed).toBe(listed);
  });
});
