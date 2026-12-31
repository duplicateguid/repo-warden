import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useEffect } from 'react';
import { act, fireEvent, render, renderHook, screen } from '@testing-library/react';
import { Link, MemoryRouter } from 'react-router';
import App, { RouteFallback, SPLIT_VIEW_LOADERS, useIdlePrefetch, useOnToggle } from './App';

const apiMock = vi.hoisted(() => ({ getConfig: vi.fn() }));
const clustersAspect = { name: 'clusters', type: 'aspect' as const, shortDescription: 'Kubernetes clusters' };
const achievementsAspect = { name: 'achievements', type: 'aspect' as const, shortDescription: 'Golem achievements' };
const familiarsAspect = { name: 'familiars', type: 'aspect' as const, shortDescription: 'Agent sessions' };
const useFamiliarsMock = vi.hoisted(() => vi.fn(() => ({ toolFound: false })));
const fetchRepos = vi.hoisted(() => vi.fn());
const viewState = vi.hoisted(() => ({ settingsError: null as Error | null, codexError: null as Error | null, repoDetailMounts: 0 }));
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
  AppShell: ({ children, destinationContext }: { children: React.ReactNode; destinationContext: { familiarsAvailable?: boolean } }) => (
    <>
      <span data-testid="familiars-in-dock">{String(destinationContext.familiarsAvailable)}</span>
      <nav>
        {['/settings', '/codex', '/codex?tab=runes', '/repo/a', '/repo/b'].map((to) => <Link key={to} to={to}>{to}</Link>)}
      </nav>
      {children}
    </>
  ),
}));
vi.mock('./views/useRepoWorkspace', () => ({
  useRepoWorkspace: () => ({ installedPlugins: workspaceState.installedPlugins, fetchRepos, busy: false, repositories: [], cantrips: {}, animationEnabled: false }),
}));
vi.mock('./components/FleetPane', () => ({ FleetPane: () => null }));
vi.mock('./components/AmendDialog', () => ({ AmendDialog: () => null }));
vi.mock('./components/BackgroundAnimation', () => ({ BackgroundAnimation: () => null }));
vi.mock('./components/UpdateBanner', () => ({ UpdateBanner: () => null }));
vi.mock('react-dnd', () => ({ DndProvider: ({ children }: { children: React.ReactNode }) => <>{children}</> }));
vi.mock('react-dnd-html5-backend', () => ({ HTML5Backend: {} }));
vi.mock('sonner', () => ({ Toaster: () => null, toast: {} }));
vi.mock('./views/RepositoriesView', () => ({ RepositoriesView: () => <div>repositories-view</div> }));
vi.mock('./views/RepoDetailView', () => ({
  RepoDetailView: () => {
    useEffect(() => { viewState.repoDetailMounts += 1; }, []);
    return <div>repo-detail-view</div>;
  },
}));
vi.mock('./views/PullRequestsView', () => ({ PullRequestsView: () => <div>pull-requests-view</div> }));
vi.mock('./views/useFamiliars', () => ({ useFamiliars: useFamiliarsMock }));
vi.mock('./views/FamiliarsView', () => ({ FamiliarsView: () => <div>familiars-view</div> }));
vi.mock('./views/ClustersView', () => ({ ClustersView: () => <div>clusters-view</div> }));
vi.mock('./views/CodexView', () => ({
  CodexView: () => {
    if (viewState.codexError) throw viewState.codexError;
    return <div>codex-view</div>;
  },
}));
vi.mock('./views/AchievementsView', () => ({ AchievementsView: () => <div>achievements-view</div> }));
vi.mock('./views/SettingsView', () => ({
  SettingsView: () => {
    if (viewState.settingsError) throw viewState.settingsError;
    return <div>settings-view</div>;
  },
}));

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
    workspaceState.installedPlugins = [clustersAspect, achievementsAspect, familiarsAspect];
    useFamiliarsMock.mockClear();
    fetchRepos.mockClear();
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

  it.each([
    { aspect: 'clusters', path: '/clusters', view: 'clusters-view' },
    { aspect: 'achievements', path: '/achievements', view: 'achievements-view' },
  ])('does not route $path while the $aspect aspect is disabled', async ({ path, view }) => {
    workspaceState.installedPlugins = [];
    renderAt(path);

    expect(await screen.findByText('repositories-view')).toBeInTheDocument();
    expect(screen.queryByText(view)).not.toBeInTheDocument();
  });

  it('sends a /familiars link to Repositories while the Familiars aspect is disabled', async () => {
    workspaceState.installedPlugins = [clustersAspect];
    renderAt('/familiars?state=needs-you');

    expect(await screen.findByText('repositories-view')).toBeInTheDocument();
    expect(screen.queryByText('familiars-view')).not.toBeInTheDocument();
    expect(useFamiliarsMock).toHaveBeenLastCalledWith(false);
  });

  it('refetches the repositories when the Familiars aspect is toggled', async () => {
    const ui = (
      <MemoryRouter>
        <App />
      </MemoryRouter>
    );
    const { rerender } = render(ui);
    expect(useFamiliarsMock).toHaveBeenLastCalledWith(true);
    expect(fetchRepos).not.toHaveBeenCalled();

    workspaceState.installedPlugins = [clustersAspect];
    rerender(
      <MemoryRouter>
        <App />
      </MemoryRouter>,
    );

    expect(fetchRepos).toHaveBeenCalledTimes(1);
  });

  it('renders the fallback as a polite status region', () => {
    render(<RouteFallback />);

    // <output> carries implicit role=status with polite live-region semantics.
    expect(screen.getByRole('status').tagName).toBe('OUTPUT');
  });
});

describe('App route error boundary', () => {
  const go = (to: string) => fireEvent.click(screen.getByRole('link', { name: to }));

  beforeEach(() => {
    viewState.settingsError = new Error('settings boom');
    viewState.codexError = null;
    viewState.repoDetailMounts = 0;
    vi.spyOn(console, 'error').mockImplementation(() => {});
  });

  afterEach(() => {
    viewState.settingsError = null;
    viewState.codexError = null;
    vi.restoreAllMocks();
  });

  it('keeps the shell when a view crashes, and recovers on navigation', async () => {
    renderAt('/settings');
    expect(await screen.findByText('This view crashed')).toBeInTheDocument();
    expect(screen.getByText('settings boom')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reload' })).toBeInTheDocument();

    go('/codex');

    expect(await screen.findByText('codex-view')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('catches a view that crashes when navigated to, from a healthy or a crashed one', async () => {
    renderAt('/repo/a');
    await screen.findByText('repo-detail-view');

    go('/settings');
    expect(await screen.findByText('settings boom')).toBeInTheDocument();

    viewState.codexError = new Error('codex boom');
    go('/codex');
    expect(await screen.findByText('codex boom')).toBeInTheDocument();
    expect(screen.getByRole('navigation')).toBeInTheDocument();
  });

  it('recovers when only the query changes, such as the tab', async () => {
    viewState.codexError = new Error('codex boom');
    renderAt('/codex');
    expect(await screen.findByText('codex boom')).toBeInTheDocument();

    viewState.codexError = null;
    go('/codex?tab=runes');

    expect(await screen.findByText('codex-view')).toBeInTheDocument();
  });

  it('does not remount a healthy view when only the repository changes', async () => {
    renderAt('/repo/a');
    await screen.findByText('repo-detail-view');

    go('/repo/b');

    expect(await screen.findByText('repo-detail-view')).toBeInTheDocument();
    expect(viewState.repoDetailMounts).toBe(1);
  });
});

describe('useOnToggle', () => {
  it.each([
    { name: 'first known value', values: [undefined, true], calls: 0 },
    { name: 'unchanged', values: [true, true], calls: 0 },
    { name: 'disabled', values: [true, false], calls: 1 },
    { name: 'disabled and enabled, unknown between', values: [true, undefined, false, true], calls: 2 },
  ])('$name', ({ values, calls }) => {
    const onChange = vi.fn();
    const { rerender } = renderHook(({ value }) => useOnToggle(value, onChange), {
      initialProps: { value: values[0] },
    });
    for (const value of values.slice(1)) rerender({ value });

    expect(onChange).toHaveBeenCalledTimes(calls);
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

describe('the Familiars dock icon', () => {
  it.each([true, false])('follows whether a tool is set up: %s', async (toolFound) => {
    workspaceState.installedPlugins = [familiarsAspect];
    useFamiliarsMock.mockReturnValue({ toolFound });
    renderAt('/');
    expect(await screen.findByTestId('familiars-in-dock')).toHaveTextContent(String(toolFound));
    useFamiliarsMock.mockReturnValue({ toolFound: false });
    workspaceState.installedPlugins = [];
  });
});
