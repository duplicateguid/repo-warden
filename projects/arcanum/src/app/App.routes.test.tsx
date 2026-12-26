import { beforeEach, describe, expect, it, vi } from 'vitest';
import { act, render, renderHook, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import App, { RouteFallback, SPLIT_VIEW_LOADERS, useIdlePrefetch } from './App';

const apiMock = vi.hoisted(() => ({ getConfig: vi.fn() }));
const clustersAspect = { name: 'clusters', type: 'aspect' as const, shortDescription: 'Kubernetes clusters' };
const workspaceState = vi.hoisted(() => ({
  installedPlugins: [] as { name: string; type: 'rune' | 'aspect'; shortDescription: string }[],
}));

vi.mock('./api/client', () => ({ api: apiMock }));
vi.mock('./context/ThemeContext', () => ({ useTheme: () => ({ theme: { light: false } }) }));
vi.mock('./hooks/useVersionCheck', () => ({
  useVersionCheck: () => ({ buildVersion: '1', isStale: false, serverVersion: '1' }),
}));
vi.mock('./hooks/useAutoReloadOnUpdate', () => ({ useAutoReloadOnUpdate: vi.fn() }));
vi.mock('./hooks/useDeepLinkNavigation', () => ({ useDeepLinkNavigation: vi.fn() }));
vi.mock('./hooks/useEscapeToHome', () => ({ useEscapeToHome: vi.fn() }));
vi.mock('./shell/ShellContext', () => ({
  ShellProvider: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  useShell: () => ({ searchQuery: '' }),
}));
vi.mock('./shell/AppShell', () => ({
  AppShell: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));
vi.mock('./views/useRepoWorkspace', () => ({
  useRepoWorkspace: () => ({ installedPlugins: workspaceState.installedPlugins, busy: false, repositories: [], cantrips: {}, animationEnabled: false }),
}));
vi.mock('./components/FleetPane', () => ({ FleetPane: () => null }));
vi.mock('./components/AmendDialog', () => ({ AmendDialog: () => null }));
vi.mock('./components/BackgroundAnimation', () => ({ BackgroundAnimation: () => null }));
vi.mock('./components/UpdateBanner', () => ({ UpdateBanner: () => null }));
vi.mock('react-dnd', () => ({ DndProvider: ({ children }: { children: React.ReactNode }) => <>{children}</> }));
vi.mock('react-dnd-html5-backend', () => ({ HTML5Backend: {} }));
vi.mock('sonner', () => ({ Toaster: () => null, toast: {} }));
vi.mock('./views/RepositoriesView', () => ({ RepositoriesView: () => <div>repositories-view</div> }));
vi.mock('./views/RepoDetailView', () => ({ RepoDetailView: () => <div>repo-detail-view</div> }));
vi.mock('./views/PullRequestsView', () => ({ PullRequestsView: () => <div>pull-requests-view</div> }));
vi.mock('./views/useFamiliars', () => ({ useFamiliars: () => ({ available: false }) }));
vi.mock('./views/FamiliarsView', () => ({ FamiliarsView: () => <div>familiars-view</div> }));
vi.mock('./views/ClustersView', () => ({ ClustersView: () => <div>clusters-view</div> }));
vi.mock('./views/CodexView', () => ({ CodexView: () => <div>codex-view</div> }));
vi.mock('./views/AchievementsView', () => ({ AchievementsView: () => <div>achievements-view</div> }));
vi.mock('./views/SettingsView', () => ({ SettingsView: () => <div>settings-view</div> }));

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <App />
    </MemoryRouter>,
  );
}

describe('App code-split routes', () => {
  beforeEach(() => {
    apiMock.getConfig.mockReset();
    apiMock.getConfig.mockResolvedValue({});
    workspaceState.installedPlugins = [clustersAspect];
  });

  // Must run before any other test: a loaded chunk is cached for the whole file.
  it('shows the lightweight fallback while a lazy chunk is pending', () => {
    renderAt('/pull-requests');

    expect(screen.getByRole('status')).toHaveTextContent('Loading');
  });

  it.each([
    { path: '/', text: 'repositories-view' },
    { path: '/pull-requests', text: 'pull-requests-view' },
    { path: '/familiars?state=needs-you', text: 'familiars-view' },
    { path: '/clusters', text: 'clusters-view' },
    { path: '/codex', text: 'codex-view' },
    { path: '/achievements', text: 'achievements-view' },
    { path: '/settings', text: 'settings-view' },
    { path: '/repo/abc', text: 'repo-detail-view' },
    { path: '/unknown', text: 'repositories-view' },
  ])('resolves the lazy view at $path', async ({ path, text }) => {
    renderAt(path);

    expect(await screen.findByText(text)).toBeInTheDocument();
  });

  it('does not route /clusters while the optional clusters aspect is disabled', async () => {
    workspaceState.installedPlugins = [];
    renderAt('/clusters');

    expect(await screen.findByText('repositories-view')).toBeInTheDocument();
    expect(screen.queryByText('clusters-view')).not.toBeInTheDocument();
  });

  it('renders the fallback as a polite status region', () => {
    render(<RouteFallback />);

    // <output> carries implicit role=status with polite live-region semantics.
    expect(screen.getByRole('status').tagName).toBe('OUTPUT');
  });
});

describe('useIdlePrefetch', () => {
  beforeEach(() => {
    vi.useRealTimers();
    Reflect.deleteProperty(globalThis, 'requestIdleCallback');
    Reflect.deleteProperty(globalThis, 'cancelIdleCallback');
  });

  it('exposes one loader per split view', () => {
    expect(SPLIT_VIEW_LOADERS).toHaveLength(6);
  });

  it('prefetches every loader once idle and swallows load failures', async () => {
    const idle = vi.fn((cb: () => void) => {
      cb();
      return 7;
    });
    const cancel = vi.fn();
    Object.defineProperty(globalThis, 'requestIdleCallback', { configurable: true, value: idle });
    Object.defineProperty(globalThis, 'cancelIdleCallback', { configurable: true, value: cancel });
    const ok = vi.fn(() => Promise.resolve());
    const failing = vi.fn(() => Promise.reject(new Error('offline')));

    const { unmount } = renderHook(() => useIdlePrefetch([ok, failing]));
    await act(async () => {
      await Promise.resolve();
    });

    expect(ok).toHaveBeenCalledTimes(1);
    expect(failing).toHaveBeenCalledTimes(1);
    unmount();
    expect(cancel).toHaveBeenCalledWith(7);
  });

  it('falls back to a timer without requestIdleCallback and cancels it on unmount', () => {
    vi.useFakeTimers();
    const load = vi.fn(() => Promise.resolve());

    const first = renderHook(() => useIdlePrefetch([load]));
    expect(load).not.toHaveBeenCalled();
    vi.advanceTimersByTime(2_000);
    expect(load).toHaveBeenCalledTimes(1);
    first.unmount();

    const second = renderHook(() => useIdlePrefetch([load]));
    second.unmount();
    vi.advanceTimersByTime(5_000);
    expect(load).toHaveBeenCalledTimes(1);
    vi.useRealTimers();
  });
});
