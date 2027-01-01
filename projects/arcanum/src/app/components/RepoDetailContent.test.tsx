import { mkdirSync } from 'node:fs';
import { afterAll, beforeAll, beforeEach, describe, expect, expectTypeOf, it, vi } from 'vitest';
import { act, fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState, type ComponentProps } from 'react';
import { MemoryRouter } from 'react-router';
import {
  getLastActiveTab,
  OverviewTab,
  RepoDetailContent,
  resolveDefaultTab,
  resolveAvailableTab,
  setLastActiveTab,
} from './RepoDetailContent';
import type { Repository, WorktreeInfo } from './RepoCard';

const { apiMock, childMockState } = vi.hoisted(() => ({
  apiMock: {
    listWorktrees: vi.fn(),
    openRepoInEditor: vi.fn(),
  },
  childMockState: {
    throwSecurity: false,
  },
}));

vi.mock('../api/client', async (original) => ({
  ...(await original<typeof import('../api/client')>()),
  api: apiMock,
}));

vi.mock('./XTerminal', () => ({
  default: ({ repoPath, visible, initialCommand, commandKey }: { repoPath: string; visible: boolean; initialCommand?: string; commandKey?: number }) => (
    <div data-testid="x-terminal">
      terminal {repoPath} {visible ? 'visible' : 'hidden'} {initialCommand} {commandKey}
    </div>
  ),
}));
vi.mock('./GolemStatsPanel', () => ({ GolemStatsPanel: () => <div data-testid="golem-stats" /> }));
vi.mock('./RepoAchievementsTab', () => ({
  RepoAchievementsTab: ({ repoId }: { repoId: string }) => <div data-testid="achievements-tab">{repoId}</div>,
}));
vi.mock('./GolemOpsTab', () => ({ GolemOpsTab: () => <div data-testid="golem-tab" /> }));
vi.mock('./security/SecurityTab', () => ({
  SecurityTab: () => {
    if (childMockState.throwSecurity) throw new Error('security boom');
    return <div data-testid="security-tab" />;
  },
}));

function ensureCoverageTmpDir() {
  try {
    mkdirSync('coverage/.tmp', { recursive: true });
  } catch {
    // Vitest can run without coverage in read-only environments.
  }
}

ensureCoverageTmpDir();
beforeAll(ensureCoverageTmpDir);
afterAll(ensureCoverageTmpDir);

function makeRepo(overrides: Partial<Repository> = {}): Repository {
  return {
    id: 'r1',
    name: 'arcanum',
    path: '/repos/arcanum',
    branch: 'main',
    status: 'clean',
    lastCommit: 'abc123',
    lastPull: '1h ago',
    ahead: 0,
    behind: 0,
    uncommittedChanges: 0,
    isGitHub: false,
    hasGolem: false,
    remoteUrl: 'git@github.com:o/arcanum.git',
    remoteProtocol: 'ssh',
    version: '1.2.3',
    worktrees: [],
    ...overrides,
  };
}

function makeWorktree(overrides: Partial<WorktreeInfo> = {}): WorktreeInfo {
  return {
    path: '/repos/arcanum-wt',
    branch: 'feature/coverage',
    head: 'abc1234',
    isMain: false,
    isBare: false,
    detached: false,
    locked: false,
    prunable: false,
    merged: false,
    status: 'clean',
    uncommittedChanges: 0,
    ahead: 0,
    behind: 0,
    remoteGone: false,
    ...overrides,
  };
}

const repoAction = vi.fn<(repoId: string, action: string) => Promise<void>>();

type OverviewProps = ComponentProps<typeof OverviewTab>;

function Overview(props: Omit<OverviewProps, 'onRepoAction' | 'busy'> & Partial<Pick<OverviewProps, 'busy'>>) {
  return <OverviewTab onRepoAction={repoAction} busy={false} {...props} />;
}

describe('OverviewTab of a blocked repository', () => {
  it('says why it cannot be synced', () => {
    const syncBlocked = { reason: 'in-the-way' as const, branch: 'main', detail: 'the whole story', files: ['a.ts'], fileCount: 1, since: '2026-01-01T00:00:00Z' };
    render(<MemoryRouter><Overview repo={makeRepo({ syncBlocked })} /></MemoryRouter>);
    expect(screen.getByRole('region', { name: "Can't sync" })).toHaveTextContent('1 file in the way');
    expect(screen.getByText('the whole story')).toBeInTheDocument();
  });
});

describe('OverviewTab editor', () => {
  it('opens the repository in the editor', async () => {
    apiMock.openRepoInEditor.mockResolvedValue({ editor: 'code' });
    apiMock.listWorktrees.mockResolvedValue({ worktrees: [] });
    render(<MemoryRouter><Overview repo={makeRepo()} familiars={null} /></MemoryRouter>);
    await userEvent.click(screen.getByRole('button', { name: 'Open in editor' }));
    expect(apiMock.openRepoInEditor).toHaveBeenCalledWith(makeRepo().id);
  });
});

function renderRepoDetail(repo: Repository, initialTab = 'overview', achievementsEnabled = false) {
  function Harness() {
    const [activeTab, setActiveTab] = useState(initialTab);
    return (
      <RepoDetailContent
        repo={repo}
        activeTab={activeTab}
        onTabChange={setActiveTab}
        initialCommand="pnpm test"
        commandKey={7}
        achievementsEnabled={achievementsEnabled}
        busy={false}
        onRepoAction={repoAction}
      />
    );
  }
  return render(<Harness />);
}

beforeEach(() => {
  ensureCoverageTmpDir();
  vi.clearAllMocks();
  apiMock.listWorktrees.mockImplementation(() => new Promise(() => {}));
  repoAction.mockResolvedValue(undefined);
  childMockState.throwSecurity = false;
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText: vi.fn().mockResolvedValue(undefined) },
  });
});

describe('RepoDetailContent overview', () => {
  it('gives each summary item its field name as title and accessible name', () => {
    render(<Overview repo={makeRepo()} />);

    const expected = [
      ['Branch', 'main'],
      ['Status', 'clean'],
      ['Version', 'v1.2.3'],
      ['Last commit', 'abc123'],
      ['Last pull', 'pulled 1h ago'],
    ];
    for (const [name, value] of expected) {
      const item = screen.getByRole('group', { name });
      expect(item).toHaveTextContent(value);
      expect(item).toHaveAttribute('title', name);
    }
  });

  it('shows a dash when there is no version', () => {
    render(<Overview repo={makeRepo({ version: undefined })} />);

    expect(screen.getByRole('group', { name: 'Version' })).toHaveTextContent('—');
  });

  it.each([
    ['ssh', 'git@github.com:o/arcanum.git', 'main', 'https://github.com/o/arcanum/tree/main'],
    ['https', 'https://user:secret@github.com/o/arcanum.git', 'feat/x', 'https://github.com/o/arcanum/tree/feat/x'],
  ] as const)('links the branch to its web page for an %s remote', (remoteProtocol, remoteUrl, branch, href) => {
    render(<Overview repo={makeRepo({ remoteProtocol, remoteUrl, branch })} />);

    const link = screen.getByRole('link', { name: branch });
    expect(link).toHaveAttribute('href', href);
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it.each([
    ['there is no remote', { remoteUrl: '' }, 'main'],
    ['HEAD is detached', { branch: 'HEAD' }, 'HEAD'],
  ])('renders the branch as plain text when %s', (_name, overrides, text) => {
    render(<Overview repo={makeRepo(overrides)} />);

    expect(screen.getByRole('group', { name: 'Branch' })).toHaveTextContent(text);
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });

  it('renders no remote URL or protocol, and only the path has a copy button', () => {
    render(<Overview repo={makeRepo()} />);

    expect(screen.queryByText('Remote')).not.toBeInTheDocument();
    expect(screen.queryByText('ssh')).not.toBeInTheDocument();
    expect(screen.queryByText('git@github.com:o/arcanum.git')).not.toBeInTheDocument();
    expect(screen.getAllByTitle('Copy')).toHaveLength(1);
    expect(screen.queryByText('Ahead')).not.toBeInTheDocument();
  });

  it('says why a repository could not be read', () => {
    render(<Overview repo={makeRepo({ status: 'unreadable', error: 'git status: stopped after 30s' })} />);
    expect(screen.getByRole('alert')).toHaveTextContent('git status: stopped after 30s');
    expect(screen.getByText('unreadable')).toBeInTheDocument();
  });

  it('renders status totals and copies the repo path', async () => {
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    render(<Overview repo={makeRepo({ remoteProtocol: 'https', status: 'diverged', ahead: 1, behind: 2, uncommittedChanges: 3 })} />);

    expect(screen.getByText('diverged')).toBeInTheDocument();
    expect(screen.getByText('1 commit')).toBeInTheDocument();
    expect(screen.getByText('2 commits')).toBeInTheDocument();
    expect(screen.getByText('3 changes')).toBeInTheDocument();

    await user.click(screen.getAllByTitle('Copy')[0]);
    expect(writeText).toHaveBeenCalledWith('/repos/arcanum');
  });

  it('says for 1.5 s that the path was copied, and no longer than it is shown', () => {
    vi.useFakeTimers();
    try {
      const { unmount } = render(<Overview repo={makeRepo()} />);
      const button = screen.getAllByTitle('Copy')[0];
      const copied = () => button.querySelector('.lucide-check') !== null;
      const timers = vi.getTimerCount();

      fireEvent.click(button);
      expect(copied()).toBe(true);
      act(() => vi.advanceTimersByTime(1499));
      expect(copied()).toBe(true);
      act(() => vi.advanceTimersByTime(1));
      expect(copied()).toBe(false);

      fireEvent.click(button);
      expect(vi.getTimerCount()).toBe(timers + 1);
      unmount();
      expect(vi.getTimerCount()).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });

  it.each([
    ['Pull', 'pull'],
    ['Sync', 'sync'],
  ])('runs %s through the shared repository action and spins until it ends', async (label, action) => {
    const user = userEvent.setup();
    let finish!: () => void;
    repoAction.mockReturnValue(new Promise<void>((resolve) => { finish = resolve; }));
    render(<Overview repo={makeRepo()} />);
    const button = screen.getByRole('button', { name: label });

    await user.click(button);

    expect(repoAction).toHaveBeenCalledWith('r1', action);
    expect(button).toBeDisabled();
    await act(async () => finish());
    expect(button).toBeEnabled();
  });

  it('offers no quick action while one is running on the repository', () => {
    render(<Overview repo={makeRepo()} busy />);

    expect(screen.getByRole('button', { name: 'Pull' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Sync' })).toBeDisabled();
  });

  // Checked by the typecheck: an optional prop would also allow undefined.
  it('requires its caller to say whether an action is running', () => {
    expectTypeOf<OverviewProps['busy']>().toEqualTypeOf<boolean>();
    expectTypeOf<ComponentProps<typeof RepoDetailContent>['busy']>().toEqualTypeOf<boolean>();
  });

  it('shows no worktrees section until it is known whether Familiars is on', () => {
    render(<Overview repo={makeRepo()} />);
    expect(screen.queryByText(/Worktrees/)).not.toBeInTheDocument();
  });

  it('counts the worktrees of the repository when Familiars is off', async () => {
    apiMock.listWorktrees.mockResolvedValue({ worktrees: [makeWorktree()] });
    render(
      <MemoryRouter>
        <Overview repo={makeRepo()} familiars={null} />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Worktrees · 1')).toBeInTheDocument();
    expect(apiMock.listWorktrees).toHaveBeenCalledWith('r1');
  });
});

describe('RepoDetailContent tabs and persisted default tab', () => {
  it('switches between the top-level tabs and gates plugin-only tabs', async () => {
    const user = userEvent.setup();
    renderRepoDetail(makeRepo({ hasGolem: true, isGitHub: true }), 'terminal');

    expect(await screen.findByRole('tablist', { name: 'Repository sections' })).toBeInTheDocument();
    for (const label of ['Overview', 'Terminal', 'Golem', 'Security']) {
      expect(screen.getByRole('tab', { name: label })).toBeInTheDocument();
    }
    expect(await screen.findByTestId('x-terminal')).toHaveTextContent('terminal /repos/arcanum visible pnpm test 7');

    expect(screen.queryByRole('tab', { name: 'Insights' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Golem' }));
    expect(screen.getByRole('tab', { name: 'Golem' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByTestId('golem-tab')).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Security' }));
    expect(screen.getByRole('tab', { name: 'Security' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByTestId('security-tab')).toBeInTheDocument();
  });

  it('loads the terminal only once its tab is first shown, then keeps it', async () => {
    const user = userEvent.setup();
    renderRepoDetail(makeRepo(), 'overview');

    await screen.findByRole('tab', { name: 'Terminal' });
    expect(screen.queryByTestId('x-terminal')).not.toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Terminal' }));
    expect(await screen.findByTestId('x-terminal')).toHaveTextContent('visible');

    await user.click(screen.getByRole('tab', { name: 'Overview' }));
    expect(screen.getByTestId('x-terminal')).toHaveTextContent('hidden');
  });

  it('omits the Golem tab when the repo does not have that plugin', async () => {
    renderRepoDetail(makeRepo(), 'overview');

    expect(await screen.findByRole('tab', { name: 'Security' })).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'Golem' })).not.toBeInTheDocument();
  });

  it('has an Achievements tab after Security on a golem repository', async () => {
    const user = userEvent.setup();
    renderRepoDetail(makeRepo({ hasGolem: true }), 'overview', true);

    const tabs = await screen.findAllByRole('tab');
    expect(tabs.at(-1)).toHaveAccessibleName('Achievements');
    expect(screen.queryByTestId('achievements-tab')).not.toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Achievements' }));
    expect(screen.getByTestId('achievements-tab')).toHaveTextContent('r1');
  });

  it.each([
    { name: 'the aspect is off', hasGolem: true, enabled: false },
    { name: 'the repository is not built with golem', hasGolem: false, enabled: true },
  ])('has no Achievements tab when $name', async ({ hasGolem, enabled }) => {
    renderRepoDetail(makeRepo({ hasGolem }), 'overview', enabled);

    expect(await screen.findByRole('tab', { name: 'Security' })).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'Achievements' })).not.toBeInTheDocument();
  });

  it.each([
    [true, true, 'achievements'],
    [true, false, 'overview'],
    [false, true, 'overview'],
  ])('resolves a remembered achievements tab (hasGolem=%s, enabled=%s) to %s', (hasGolem, enabled, expected) => {
    setLastActiveTab('achievements');
    expect(resolveDefaultTab(makeRepo({ hasGolem }), enabled)).toBe(expected);
    setLastActiveTab('overview');
  });

  it('stores and resolves the last active tab with plugin fallbacks', () => {
    setLastActiveTab('golem');
    expect(getLastActiveTab()).toBe('golem');
    expect(resolveDefaultTab(makeRepo({ hasGolem: false }))).toBe('overview');

    setLastActiveTab('security');
    expect(resolveDefaultTab(makeRepo({ hasGolem: false }))).toBe('security');
  });

  it.each([
    ['golem', true, 'golem'],
    ['golem', false, 'overview'],
    ['security', false, 'security'],
    ['retired-tab', true, 'overview'],
  ])('resolves tab %s (hasGolem=%s) to %s', (tab, hasGolem, expected) => {
    expect(resolveAvailableTab(tab, makeRepo({ hasGolem }))).toBe(expected);
  });

  it('falls back to overview when the remembered tab is unknown', () => {
    setLastActiveTab('retired-tab');
    expect(resolveDefaultTab(makeRepo({ hasGolem: true }))).toBe('overview');
    setLastActiveTab('overview');
  });

  it('renders and recovers from a tab error boundary fallback', async () => {
    const user = userEvent.setup();
    const consoleSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
    childMockState.throwSecurity = true;

    renderRepoDetail(makeRepo(), 'security');

    expect(await screen.findByText('Security tab crashed')).toBeInTheDocument();
    expect(screen.getByText('security boom')).toBeInTheDocument();
    expect(consoleSpy).toHaveBeenCalled();

    childMockState.throwSecurity = false;
    await user.click(screen.getByRole('button', { name: /try again/i }));
    expect(await screen.findByTestId('security-tab')).toBeInTheDocument();

    consoleSpy.mockRestore();
  });
});
