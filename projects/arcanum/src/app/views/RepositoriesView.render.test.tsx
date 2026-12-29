import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { RepositoriesView, pinnedCount, repoCountSubtitle } from './RepositoriesView';
import type { RepoWorkspace, SortMode } from './useRepoWorkspace';

vi.mock('../components/RepoCard', () => ({
  RepoCard: (props: any) => <div data-testid="repo-card">{props.repo?.name}</div>,
}));

vi.mock('../components/RepoCardTarot', () => ({
  RepoCardTarot: (props: any) => <div data-testid="tarot-card">{props.repo?.name}</div>,
}));

vi.mock('../context/PRBadgesContext', () => ({
  PRBadgesProvider: (props: any) => <div data-testid="pr-badges">{props.children}</div>,
}));

vi.mock('../components/FleetMenu', () => ({
  FleetMenu: (props: any) => <div data-testid="fleet-menu" data-compact={String(!!props.compact)} />,
}));

const published = vi.hoisted(() => ({ subtitle: undefined as string | undefined }));

vi.mock('../shell/ShellContext', () => ({
  useTopbar: (meta: { subtitle?: string }) => { published.subtitle = meta.subtitle; },
  TopbarActions: ({ children }: any) => <div data-testid="header-actions">{children}</div>,
}));

const look = vi.hoisted(() => ({ skin: 'ledger' }));

vi.mock('../context/AppearanceContext', () => ({
  useAppearance: () => ({ appearance: { workspaceWidth: 'comfortable', skin: look.skin } }),
}));

type Repo = {
  id: string;
  name: string;
  path: string;
  branch: string;
  status: string;
  lastCommit: string;
  lastPull: string;
  ahead: number;
  behind: number;
  uncommittedChanges: number;
  isGitHub: boolean;
  hasGolem: boolean;
  remoteUrl: string;
  remoteProtocol: string;
};

const baseRepos: Repo[] = [
  repo('repo-a', 'Alpha'),
  repo('repo-b', 'Beta', { status: 'uncommitted', uncommittedChanges: 2 }),
  repo('repo-c', 'Gamma', { status: 'behind', behind: 3 }),
];

function repo(id: string, name: string, overrides: Partial<Repo> = {}): Repo {
  return {
    id,
    name,
    path: `/workspace/${name}`,
    branch: 'main',
    status: 'clean',
    lastCommit: 'abc123',
    lastPull: '2026-06-27T00:00:00.000Z',
    ahead: 0,
    behind: 0,
    uncommittedChanges: 0,
    isGitHub: true,
    hasGolem: false,
    remoteUrl: `git@example.com:${name}.git`,
    remoteProtocol: 'ssh',
    ...overrides,
  };
}

function minutesAgo(minutes: number): string {
  return new Date(Date.now() - minutes * 60_000).toISOString();
}

function makeWs(overrides: Partial<RepoWorkspace> = {}): RepoWorkspace {
  const repositories = (overrides.repositories as Repo[] | undefined) ?? baseRepos;
  const pinnedRepos = (overrides.pinnedRepos as Repo[] | undefined) ?? [repositories[0]];
  const unpinnedRepos = (overrides.unpinnedRepos as Repo[] | undefined) ?? repositories.slice(1);
  const sortedAndFilteredRepos =
    (overrides.sortedAndFilteredRepos as Repo[] | undefined) ?? [...pinnedRepos, ...unpinnedRepos];

  return {
    repositories,
    loading: false,
    loadingRepos: new Set<string>(),
    refreshStatus: { enabled: true, lastRefreshed: minutesAgo(5), interval: 15 },
    cantrips: {},
    prDisplayFields: undefined,
    syncErrors: new Map<string, string>(),
    sortMode: 'attention',
    setSortMode: vi.fn(),
    showSortMenu: false,
    setShowSortMenu: vi.fn(),
    statusFilter: 'all',
    setStatusFilter: vi.fn(),
    showFilters: false,
    setShowFilters: vi.fn(),
    filterOrder: ['all', 'needs-attention', 'pending-prs', 'clean', 'uncommitted'],
    filterLabels: {
      all: 'All',
      'needs-attention': 'Needs Attention',
      'pending-prs': 'Pending PRs',
      clean: 'Clean',
      uncommitted: 'Uncommitted',
    },
    statusCounts: {
      all: repositories.length,
      'needs-attention': 1,
      'pending-prs': 1,
      clean: 1,
      uncommitted: 1,
    },
    sortedAndFilteredRepos,
    pinnedRepos,
    unpinnedRepos,
    pinnedIds: new Set<string>([repositories[0]?.id].filter(Boolean)),
    frozenIds: new Set<string>(),
    effectivePinnedIds: new Set<string>([repositories[0]?.id].filter(Boolean)),
    activeDocsRepoId: undefined,
    docsStatus: { running: false, repo: undefined },
    handleRepoAction: vi.fn(),
    handleRunInTerminal: vi.fn(),
    handleRunFleetCantrip: vi.fn(),
    handleGlobalAction: vi.fn(),
    handlePRLoaded: vi.fn(),
    handleDocsToggle: vi.fn(),
    moveRepo: vi.fn(),
    onDropRepo: vi.fn(),
    fetchRepos: vi.fn(),
    ...overrides,
  } as unknown as RepoWorkspace;
}

/** Let the lazily loaded presenters arrive; timers are faked, so polling would not advance. */
async function loaded() {
  await act(() => vi.dynamicImportSettled());
}

function renderView(overrides: Partial<RepoWorkspace> = {}) {
  const ws = makeWs(overrides);
  return { ws, ...render(<RepositoriesView ws={ws} />) };
}

describe('RepositoriesView rendering', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-06-27T12:00:00.000Z'));
  });

  afterEach(() => {
    look.skin = 'ledger';
    vi.useRealTimers();
    vi.clearAllMocks();
  });

  it('shows the loading skeleton without rendering repository cards', () => {
    renderView({ loading: true });

    expect(screen.getByRole('status', { name: 'Loading repositories' })).toBeInTheDocument();
    expect(screen.queryByTestId('repo-card')).not.toBeInTheDocument();
  });

  it('announces the repositories that cannot be synced', () => {
    const syncBlocked = { reason: 'uncommitted', branch: 'main', detail: '', files: [], fileCount: 1, since: '' };
    const { container, rerender } = renderView({ loading: true });
    const region = container.querySelector('[aria-live="polite"]')!;
    expect(region).toBeEmptyDOMElement();

    rerender(<RepositoriesView ws={makeWs({ loading: true, repositories: [{ ...baseRepos[0], syncBlocked }, baseRepos[1]] } as unknown as Partial<RepoWorkspace>)} />);
    expect(region).toHaveTextContent(/^Can't sync: Alpha$/);
  });

  // First in the file to draw cards, so their code has not loaded yet.
  it('holds each card place while the card code loads', async () => {
    const { container } = renderView();

    expect(container.querySelectorAll('.arc-skeleton').length).toBeGreaterThan(0);
    await loaded();
    expect(screen.getAllByTestId('repo-card')).toHaveLength(3);
    expect(container.querySelector('.arc-skeleton')).toBeNull();
    expect(screen.queryByRole('complementary')).not.toBeInTheDocument();
  });

  it.each([
    { loading: true, loaded: 0 },
    { loading: false, loaded: 1 },
  ])('loads the badges only with the cards, loading=$loading', ({ loading, loaded }) => {
    renderView({ loading });
    expect(screen.queryAllByTestId('pr-badges')).toHaveLength(loaded);
  });

  it.each<[string, Partial<RepoWorkspace>]>([
    ['unpinned', {}],
    ['pinned', { pinnedRepos: baseRepos as never, unpinnedRepos: [] }],
  ])('deals Tarot cards with one deck after the last card of the %s grid', async (_grid, overrides) => {
    look.skin = 'tarot';
    renderView(overrides);
    await loaded();

    const cards = screen.getAllByTestId('tarot-card');
    const deck = screen.getByRole('complementary', { name: 'Deck summary' });
    expect(cards).toHaveLength(3);
    expect(deck.previousElementSibling).toBe(cards[2]);
    expect(deck).toHaveTextContent('3Repositories');
    expect(deck).toHaveTextContent('1Pinned');
    expect(deck.parentElement).toHaveClass('grid-cols-[repeat(auto-fill,minmax(14rem,1fr))]');
  });

  it('renders pinned and unpinned repository grids', async () => {
    renderView();
    await loaded();

    expect(screen.getByText('Pinned')).toBeInTheDocument();
    expect(screen.getByText('All Repositories')).toBeInTheDocument();
    expect(screen.getAllByTestId('repo-card')).toHaveLength(3);
  });

  it('labels the pinned section', () => {
    renderView({ pinnedIds: new Set(['repo-a']) });

    expect(screen.getByText('Pinned')).toBeInTheDocument();
  });

  it('shows the empty tracked-repositories state and scans on click', () => {
    const { ws } = renderView({
      repositories: [],
      sortedAndFilteredRepos: [],
      pinnedRepos: [],
      unpinnedRepos: [],
      pinnedIds: new Set(),
    });

    expect(screen.getByText('No repositories tracked yet')).toBeInTheDocument();
    const scanButtons = screen.getAllByRole('button', { name: /Scan for Repos/i });
    fireEvent.click(scanButtons[scanButtons.length - 1]);
    expect(ws.handleGlobalAction).toHaveBeenCalledWith('scan');
  });

  it('shows the no-filter-matches empty state with recovery guidance', () => {
    renderView({ sortedAndFilteredRepos: [], pinnedRepos: [], unpinnedRepos: [] });

    expect(screen.getByText('No repositories match the current filters')).toBeInTheDocument();
    expect(screen.getByText(/Clear the status filter or search to see them all/)).toBeInTheDocument();
  });

  it('renders filter buttons, applies a filter, and clears it', () => {
    const { ws } = renderView({ showFilters: true, statusFilter: 'clean' });

    fireEvent.click(screen.getByRole('button', { name: 'Uncommitted (1)' }));
    expect(ws.setStatusFilter).toHaveBeenCalledWith('uncommitted');

    fireEvent.click(screen.getByRole('button', { name: /Clear/i }));
    expect(ws.setStatusFilter).toHaveBeenCalledWith('all');
  });

  it('omits filter buttons while filters are hidden', () => {
    renderView({ showFilters: false });

    expect(screen.queryByRole('button', { name: 'All (3)' })).not.toBeInTheDocument();
  });

  it('renders the sort menu and selects a sort option', () => {
    const { ws } = renderView({ showSortMenu: true, sortMode: 'attention' });

    expect(screen.getByRole('button', { name: 'Needs Attention' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Name (Z→A)' }));
    expect(ws.setSortMode).toHaveBeenCalledWith('name-desc');
    expect(ws.setShowSortMenu).toHaveBeenCalledWith(false);
  });

  it('toggles the filter and sort toolbar buttons', () => {
    const { ws } = renderView({ showFilters: false, showSortMenu: false });

    fireEvent.click(screen.getByRole('button', { name: 'Filter by status' }));
    expect(ws.setShowFilters).toHaveBeenCalledWith(true);

    fireEvent.click(screen.getByRole('button', { name: 'Sort repositories' }));
    expect(ws.setShowSortMenu).toHaveBeenCalledWith(true);
  });

  it('runs toolbar global actions and disables sync while repos are loading', () => {
    const { ws } = renderView({ loadingRepos: new Set(['repo-a']) });

    const syncAll = screen.getByRole('button', { name: /Sync All/i });
    expect(syncAll).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: /Scan for Repos/i }));
    expect(ws.handleGlobalAction).toHaveBeenCalledWith('scan');
  });

  it('runs Sync All from the toolbar when no repo is loading', () => {
    const { ws } = renderView({ loadingRepos: new Set() });

    fireEvent.click(screen.getByRole('button', { name: /Sync All/i }));
    expect(ws.handleGlobalAction).toHaveBeenCalledWith('syncAll');
  });

  it.each<[number, string]>([
    [0.5, 'just now'],
    [5, '5m ago'],
    [120, '2h ago'],
    [3 * 24 * 60, '3d ago'],
    [14 * 24 * 60, '2w ago'],
  ])('formats refresh times as %s minutes ago -> %s', (minutes, expected) => {
    renderView({ refreshStatus: { enabled: true, running: false, lastRefreshed: minutesAgo(minutes), interval: 15 } });

    expect(screen.getByText('Last refreshed:')).toBeInTheDocument();
    expect(screen.getByText(expected)).toBeInTheDocument();
  });

  it('shows the first-refresh status when refresh has not completed', () => {
    renderView({ refreshStatus: { enabled: true, running: false, interval: 30 } });

    expect(screen.getByText('Awaiting first refresh')).toBeInTheDocument();
    expect(screen.getByText('(every 30m)')).toBeInTheDocument();
  });

  it.each([null, { enabled: false, running: false, interval: 15 }])('hides refresh status when disabled: %s', (refreshStatus) => {
    renderView({ refreshStatus });

    expect(screen.queryByText(/Last refreshed:/)).not.toBeInTheDocument();
    expect(screen.queryByText('Awaiting first refresh')).not.toBeInTheDocument();
  });

  it.each<[SortMode, string]>([
    ['attention', 'Needs Attention'],
    ['manual', 'Manual (Drag & Drop)'],
  ])('summarizes pinned count and %s sorting', (sortMode, label) => {
    renderView({ sortMode, pinnedIds: new Set(['repo-a', 'repo-b']) });

    expect(published.subtitle).toBe('3 of 3 · 2 pinned');
    expect(screen.getByRole('button', { name: 'Sort repositories' })).toHaveAttribute('title', `Sort: ${label}`);
  });

  it('puts Sync All, Scan and the compact Fleet menu in the header', () => {
    renderView();
    const header = screen.getByTestId('header-actions');

    expect(header).toContainElement(screen.getByRole('button', { name: /Sync All/i }));
    expect(header).toContainElement(screen.getByRole('button', { name: 'Scan for Repos' }));
    expect(screen.getByTestId('fleet-menu')).toHaveAttribute('data-compact', 'true');
  });

  it.each<[string, Partial<RepoWorkspace>, string]>([
    ['pinned', {}, 'Pinned'],
    ['docs', { pinnedIds: new Set() }, 'Docs'],
    ['all', { pinnedRepos: [], unpinnedRepos: baseRepos as never }, 'All Repositories'],
    ['all', { loading: true }, 'All Repositories'],
  ])('puts filter and sort on the first section line (%s)', (_kind, overrides, heading) => {
    renderView(overrides);
    const line = screen.getAllByRole('heading', { level: 2 })[0];

    expect(line).toHaveTextContent(heading);
    expect(line.parentElement).toContainElement(screen.getByRole('button', { name: 'Filter by status' }));
    expect(line.parentElement).toContainElement(screen.getByRole('button', { name: 'Sort repositories' }));
  });

  it('marks the filter button while a filter is applied', () => {
    renderView({ statusFilter: 'clean' });

    expect(screen.getByTestId('filter-active-dot')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Filter by status' })).toHaveAttribute('title', 'Filter by status: Clean');
  });

  it('leaves the filter button unmarked when nothing is filtered', () => {
    renderView();

    expect(screen.queryByTestId('filter-active-dot')).not.toBeInTheDocument();
  });
});

describe('pinnedCount', () => {
  it('counts only pinned ids that still have a repository', () => {
    const repositories = [{ id: 'a' }, { id: 'b' }, { id: 'c' }] as Parameters<typeof pinnedCount>[0]['repositories'];
    expect(pinnedCount({ repositories, pinnedIds: new Set(['a', 'c', 'gone', 'renamed']) })).toBe(2);
  });
});

describe('repoCountSubtitle', () => {
  it.each<[number, number, number, string]>([
    [11, 11, 5, '11 of 11 · 5 pinned'],
    [3, 11, 0, '3 of 11'],
    [0, 0, 0, '0 of 0'],
  ])('%s shown of %s with %s pinned', (shown, total, pinned, expected) => {
    expect(repoCountSubtitle(shown, total, pinned)).toBe(expected);
  });
});
