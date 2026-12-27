import { mkdirSync } from 'node:fs';
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import {
  bulkRemoveDescription,
  getLastActiveTab,
  OverviewTab,
  removeWorktreesInBulk,
  RepoDetailContent,
  resolveDefaultTab,
  resolveAvailableTab,
  setLastActiveTab,
} from './RepoDetailContent';
import type { RepoWorktree, Session } from '../api/client';
import type { Repository, WorktreeInfo } from './RepoCard';

const { apiMock, confirmMock, toastMock, childMockState } = vi.hoisted(() => ({
  apiMock: {
    listWorktrees: vi.fn(),
    pullRepo: vi.fn(),
    syncRepo: vi.fn(),
    removeWorktree: vi.fn(),
    pruneWorktrees: vi.fn(),
    openTerminal: vi.fn(),
    resumeSession: vi.fn(),
  },
  confirmMock: vi.fn(),
  toastMock: {
    error: vi.fn(),
    success: vi.fn(),
  },
  childMockState: {
    throwSecurity: false,
  },
}));

vi.mock('../api/client', async (original) => ({
  ...(await original<typeof import('../api/client')>()),
  api: apiMock,
}));

vi.mock('@loom/ui/confirm-dialog', () => ({
  useConfirmDialog: () => [<div data-testid="confirm-dialog" key="confirm-dialog" />, confirmMock],
}));

vi.mock('sonner', () => ({
  toast: toastMock,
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
    ...overrides,
  };
}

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
      />
    );
  }
  return render(<Harness />);
}

beforeEach(() => {
  ensureCoverageTmpDir();
  vi.clearAllMocks();
  apiMock.listWorktrees.mockImplementation(() => new Promise(() => {}));
  apiMock.pullRepo.mockResolvedValue(makeRepo());
  apiMock.syncRepo.mockResolvedValue({ result: { status: 'ok', detail: 'Already up to date' }, repo: makeRepo() });
  apiMock.removeWorktree.mockResolvedValue({ worktrees: [] });
  apiMock.pruneWorktrees.mockResolvedValue({ worktrees: [] });
  confirmMock.mockResolvedValue(true);
  childMockState.throwSecurity = false;
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText: vi.fn().mockResolvedValue(undefined) },
  });
});

describe('RepoDetailContent overview', () => {
  it('gives each summary item its field name as title and accessible name', () => {
    render(<OverviewTab repo={makeRepo()} />);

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
    render(<OverviewTab repo={makeRepo({ version: undefined })} />);

    expect(screen.getByRole('group', { name: 'Version' })).toHaveTextContent('—');
  });

  it.each([
    ['ssh', 'git@github.com:o/arcanum.git', 'main', 'https://github.com/o/arcanum/tree/main'],
    ['https', 'https://user:secret@github.com/o/arcanum.git', 'feat/x', 'https://github.com/o/arcanum/tree/feat/x'],
  ] as const)('links the branch to its web page for an %s remote', (remoteProtocol, remoteUrl, branch, href) => {
    render(<OverviewTab repo={makeRepo({ remoteProtocol, remoteUrl, branch })} />);

    const link = screen.getByRole('link', { name: branch });
    expect(link).toHaveAttribute('href', href);
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it.each([
    ['there is no remote', { remoteUrl: '' }, 'main'],
    ['HEAD is detached', { branch: 'HEAD' }, 'HEAD'],
  ])('renders the branch as plain text when %s', (_name, overrides, text) => {
    render(<OverviewTab repo={makeRepo(overrides)} />);

    expect(screen.getByRole('group', { name: 'Branch' })).toHaveTextContent(text);
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });

  it('renders no remote URL or protocol, and only the path has a copy button', () => {
    render(<OverviewTab repo={makeRepo()} />);

    expect(screen.queryByText('Remote')).not.toBeInTheDocument();
    expect(screen.queryByText('ssh')).not.toBeInTheDocument();
    expect(screen.queryByText('git@github.com:o/arcanum.git')).not.toBeInTheDocument();
    expect(screen.getAllByTitle('Copy')).toHaveLength(1);
    expect(screen.queryByText('Ahead')).not.toBeInTheDocument();
  });

  it('renders status totals and copies the repo path', async () => {
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    render(<OverviewTab repo={makeRepo({ remoteProtocol: 'https', status: 'diverged', ahead: 1, behind: 2, uncommittedChanges: 3 })} />);

    expect(screen.getByText('diverged')).toBeInTheDocument();
    expect(screen.getByText('1 commit')).toBeInTheDocument();
    expect(screen.getByText('2 commits')).toBeInTheDocument();
    expect(screen.getByText('3 changes')).toBeInTheDocument();

    await user.click(screen.getAllByTitle('Copy')[0]);
    expect(writeText).toHaveBeenCalledWith('/repos/arcanum');
  });

  it('handles pull and sync success and failure toasts', async () => {
    const user = userEvent.setup();
    render(<OverviewTab repo={makeRepo()} />);

    await user.click(screen.getByRole('button', { name: /pull/i }));
    await waitFor(() => expect(apiMock.pullRepo).toHaveBeenCalledWith('r1'));
    expect(toastMock.success).toHaveBeenCalledWith('Pulled arcanum');

    await user.click(screen.getByRole('button', { name: /sync/i }));
    await waitFor(() => expect(apiMock.syncRepo).toHaveBeenCalledWith('r1'));
    expect(toastMock.success).toHaveBeenCalledWith('arcanum: Already up to date');

    apiMock.pullRepo.mockRejectedValueOnce(new Error('network down'));
    apiMock.syncRepo.mockRejectedValueOnce(new Error('rebase needed'));
    await user.click(screen.getByRole('button', { name: /pull/i }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Pull failed: network down'));
    await user.click(screen.getByRole('button', { name: /sync/i }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Sync failed: rebase needed'));
  });

  it('shows a load failure toast for worktrees', async () => {
    apiMock.listWorktrees.mockRejectedValueOnce(new Error('git worktree failed'));
    render(<OverviewTab repo={makeRepo()} />);

    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to load worktrees: git worktree failed'));
  });
});

describe('RepoDetailContent worktrees', () => {
  const session: Session = {
    id: 's-1',
    name: 'Tidy the importer',
    cwd: '/repos/arcanum',
    status: 'waiting',
    waitingFor: 'an answer',
    statusSince: '2026-01-12T11:57:00Z',
    startedAt: '2026-01-12T08:00:00Z',
    origin: 'claude-cli',
  };
  const detail = (overrides: Partial<RepoWorktree>): RepoWorktree => ({
    ...makeWorktree(),
    ahead: 0,
    behind: 0,
    remoteGone: false,
    ...overrides,
  });
  const rowNames = () => screen.getAllByRole('row').slice(1).map((row) => within(row).getAllByRole('cell')[1].getAttribute('title'));

  it('lists the linked worktrees in one table, most urgent first, and copies a path', async () => {
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    const worktrees = [
      detail({ path: '/repos/arcanum', branch: 'main', isMain: true }),
      detail({ path: '/repos/missing', branch: '', head: 'def5678', detached: true, prunable: true, merged: true, status: 'behind', state: 'orphaned' }),
      detail({ path: '/repos/feature', branch: 'feature/coverage', merged: true, status: 'ahead', state: 'landed', ahead: 2, behind: 1 }),
      detail({ path: '/repos/arcanum/.claude/worktrees/locked', branch: 'feature/locked', locked: true, status: 'conflict', uncommittedChanges: 2, state: 'at-risk' }),
      detail({
        path: '/repos/asked',
        branch: 'feature/asked',
        state: 'needs-you',
        session,
        pr: { number: 7, url: 'https://github.com/example-org/arcanum/pull/7', state: 'OPEN', isDraft: true },
      }),
    ];
    apiMock.listWorktrees.mockResolvedValueOnce({ worktrees });

    render(<OverviewTab repo={makeRepo({ isGitHub: true })} />);

    expect(await screen.findByText('Worktrees · 4')).toBeInTheDocument();
    expect(screen.getByText('Prune stale (2)')).toBeInTheDocument();
    expect(screen.getAllByRole('table', { name: 'Worktrees' })).toHaveLength(1);
    expect(screen.getAllByRole('columnheader').map((cell) => cell.textContent)).toEqual([
      'Status icon', 'Worktree', 'Made by', 'State', 'In state', 'PR', 'Actions',
    ]);
    // The idle main checkout is not listed; the rest run from needs you to orphaned.
    expect(rowNames()).toEqual([
      'feature/asked\n/repos/asked',
      'feature/locked\n/repos/arcanum/.claude/worktrees/locked',
      'feature/coverage\n/repos/feature',
      'detached @ def5678\n/repos/missing',
    ]);

    const asked = screen.getByRole('row', { name: /feature\/asked/ });
    expect(within(asked).getByRole('img', { name: 'Needs you' })).toBeInTheDocument();
    expect(within(asked).getByText('Waiting for an answer · Clean')).toBeInTheDocument();
    expect(within(asked).getByText('Claude CLI')).toBeInTheDocument();
    expect(within(asked).getByRole('link', { name: 'Pull request #7, open draft' })).toBeInTheDocument();
    expect(screen.getByText('Locked · Conflict (2)')).toBeInTheDocument();
    expect(screen.getByText('Merged · Ahead')).toBeInTheDocument();
    expect(screen.getByRole('img', { name: '2 ahead, 1 behind' })).toHaveTextContent('↑2 ↓1');
    expect(screen.getByText('Missing · Merged · Behind')).toBeInTheDocument();
    expect(within(screen.getByRole('row', { name: /feature\/locked/ })).getByText('Claude')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Copy path: /repos/feature' }));
    expect(writeText).toHaveBeenCalledWith('/repos/feature');
  });

  it('opens a terminal in a worktree and opens its session, but never removes one with a live session', async () => {
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    const main = detail({ path: '/repos/arcanum', branch: 'main', isMain: true, state: 'active', session: { ...session, status: 'busy', waitingFor: undefined } });
    const idle = detail({ path: '/repos/idle', branch: 'feature/idle', state: 'parked' });
    apiMock.listWorktrees.mockResolvedValueOnce({ worktrees: [idle, main] });
    apiMock.openTerminal.mockResolvedValueOnce({ method: 'terminal-emulator', terminal: 'ghostty' }).mockRejectedValueOnce(new Error('no terminal'));
    apiMock.resumeSession.mockResolvedValueOnce({ method: 'clipboard', command: 'claude --resume s-1' });

    render(<OverviewTab repo={makeRepo()} />);

    // The main checkout is listed while a session is in it, first because it is the more urgent.
    const busy = await screen.findByRole('row', { name: /main \(main checkout\)/ });
    expect(rowNames()[0]).toBe('main (main checkout)\n/repos/arcanum');
    expect(within(busy).getByText('Tidy the importer · Clean')).toBeInTheDocument();
    expect(within(busy).queryByRole('checkbox')).not.toBeInTheDocument();
    expect(within(busy).queryByRole('button', { name: /^Remove/ })).not.toBeInTheDocument();
    expect(screen.getByText('Worktrees · 1')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Open terminal: feature/idle' }));
    await waitFor(() => expect(apiMock.openTerminal).toHaveBeenCalledWith('r1', '/repos/idle'));
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith('Opened a ghostty window'));

    await user.click(screen.getByRole('button', { name: 'Open terminal: main' }));
    await waitFor(() => expect(apiMock.openTerminal).toHaveBeenLastCalledWith('r1', undefined));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to open terminal: no terminal'));

    await user.click(screen.getByRole('button', { name: 'Open: main' }));
    await waitFor(() => expect(apiMock.resumeSession).toHaveBeenCalledWith('s-1'));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('claude --resume s-1'));
  });

  it('shows nothing when the only worktree is the idle main checkout', async () => {
    apiMock.listWorktrees.mockResolvedValueOnce({ worktrees: [makeWorktree({ path: '/repos/arcanum', branch: 'main', isMain: true })] });
    render(<OverviewTab repo={makeRepo()} />);
    await waitFor(() => expect(screen.queryByText(/Loading worktrees/)).not.toBeInTheDocument());
    expect(screen.queryByText(/^Worktrees/)).not.toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('removes clean and dirty worktrees after confirmation and skips removal when cancelled', async () => {
    const user = userEvent.setup();
    const clean = makeWorktree({ path: '/repos/clean', branch: 'feature/clean' });
    const dirty = makeWorktree({ path: '/repos/dirty', branch: 'feature/dirty', locked: true, uncommittedChanges: 1 });
    apiMock.listWorktrees.mockResolvedValueOnce({ worktrees: [clean, dirty] });
    apiMock.removeWorktree
      .mockResolvedValueOnce({ worktrees: [dirty] })
      .mockResolvedValueOnce({ worktrees: [] });

    const first = render(<OverviewTab repo={makeRepo()} />);
    await screen.findByText('feature/clean');

    await user.click(screen.getByRole('button', { name: 'Remove: feature/clean' }));
    await waitFor(() => expect(apiMock.removeWorktree).toHaveBeenCalledWith('r1', '/repos/clean', false));
    expect(toastMock.success).toHaveBeenCalledWith('Removed worktree feature/clean');

    await user.click(screen.getByRole('button', { name: 'Remove: feature/dirty' }));
    await waitFor(() => expect(apiMock.removeWorktree).toHaveBeenCalledWith('r1', '/repos/dirty', true));
    expect(confirmMock).toHaveBeenLastCalledWith(expect.objectContaining({ description: expect.stringContaining('force-removed') }));
    first.unmount();

    apiMock.listWorktrees.mockResolvedValueOnce({ worktrees: [clean] });
    confirmMock.mockResolvedValueOnce(false);
    render(<OverviewTab repo={makeRepo()} />);
    await screen.findByText('feature/clean');
    await user.click(screen.getByRole('button', { name: 'Remove: feature/clean' }));
    expect(apiMock.removeWorktree).toHaveBeenCalledTimes(2);
  });

  it('shows errors from remove and prune actions and says what a prune did', async () => {
    const user = userEvent.setup();
    const stale = detail({ path: '/repos/stale', branch: 'feature/stale', merged: true, state: 'landed' });
    apiMock.listWorktrees.mockResolvedValue({ worktrees: [stale] });
    apiMock.removeWorktree.mockRejectedValueOnce(new Error('busy'));
    apiMock.pruneWorktrees
      .mockRejectedValueOnce(new Error('permission denied'))
      .mockResolvedValueOnce({ worktrees: [stale], removed: [], skipped: [{ path: '/repos/stale', reason: 'live session' }] })
      // A server that does not report what it removed yet.
      .mockResolvedValueOnce({ worktrees: [] });

    render(<OverviewTab repo={makeRepo()} />);
    await screen.findByText('feature/stale');

    await user.click(screen.getByRole('button', { name: 'Remove: feature/stale' }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Remove failed: busy'));

    await user.click(screen.getByRole('button', { name: 'Prune stale (1)' }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Prune failed: permission denied'));

    await user.click(screen.getByRole('button', { name: 'Prune stale (1)' }));
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith('Pruned 0, skipped 1'));
    expect(confirmMock).toHaveBeenLastCalledWith(expect.objectContaining({ description: expect.stringMatching(/live agent session.*Files git ignores in them.*are deleted too/) }));

    await user.click(screen.getByRole('button', { name: 'Prune stale (1)' }));
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith('Pruned stale worktrees'));
    expect(apiMock.pruneWorktrees).toHaveBeenCalledWith('r1');
    await waitFor(() => expect(screen.queryByRole('table')).not.toBeInTheDocument());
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

describe('RepoDetailContent bulk worktree removal', () => {
  const liveSession: Session = {
    id: 's-2',
    name: 'Mend the kite',
    cwd: '/repos/other',
    status: 'busy',
    statusSince: '2026-01-12T11:57:00Z',
    startedAt: '2026-01-12T08:00:00Z',
    origin: 'claude-cli',
  };
  const clean = makeWorktree({ path: '/repos/clean', branch: 'feature/clean' });
  const other = makeWorktree({ path: '/repos/other', branch: 'feature/other' });
  const dirty = makeWorktree({ path: '/repos/dirty', branch: 'feature/dirty', uncommittedChanges: 3 });
  const main = makeWorktree({ path: '/repos/arcanum', branch: 'main', isMain: true });

  async function renderWorktrees(worktrees: Array<WorktreeInfo & { session?: Session }>) {
    apiMock.listWorktrees.mockResolvedValue({ worktrees });
    render(<OverviewTab repo={makeRepo()} />);
    await screen.findByText(worktreeLabelOf(worktrees.find((w) => !w.isMain)!));
  }

  function worktreeLabelOf(wt: WorktreeInfo): string {
    return wt.branch;
  }

  it('offers no bulk actions until something is selected', async () => {
    await renderWorktrees([main, clean, other]);

    expect(screen.getByText('Select all')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Force remove/ })).not.toBeInTheDocument();
    // The main checkout is not a linked worktree and is never selectable.
    expect(screen.queryByLabelText('Select worktree main')).not.toBeInTheDocument();
  });

  it('selects and deselects every worktree with the header checkbox', async () => {
    const user = userEvent.setup();
    await renderWorktrees([main, clean, other]);

    await user.click(screen.getByLabelText('Select all worktrees'));
    expect(screen.getByText('2 selected')).toBeInTheDocument();
    expect(screen.getByLabelText('Select worktree feature/clean')).toBeChecked();
    expect(screen.getByLabelText('Select worktree feature/other')).toBeChecked();

    await user.click(screen.getByLabelText('Select all worktrees'));
    expect(screen.getByText('Select all')).toBeInTheDocument();
    expect(screen.getByLabelText('Select worktree feature/clean')).not.toBeChecked();
  });

  it('never selects a worktree with a live session, and drops one from the selection when a session starts in it', async () => {
    const user = userEvent.setup();
    const held = { ...other, session: liveSession };
    await renderWorktrees([main, clean, other, dirty]);

    await user.click(screen.getByLabelText('Select all worktrees'));
    expect(screen.getByRole('button', { name: 'Force remove (3)' })).toBeInTheDocument();

    // Removing one row brings back a list in which a session has moved into another selected row.
    apiMock.removeWorktree.mockResolvedValueOnce({ worktrees: [main, held, dirty] });
    await user.click(screen.getByRole('button', { name: 'Remove: feature/clean' }));
    await waitFor(() => expect(screen.queryByLabelText('Select worktree feature/other')).not.toBeInTheDocument());
    expect(screen.getByRole('button', { name: 'Force remove (1)' })).toBeInTheDocument();
    expect(screen.getByLabelText('Select all worktrees')).toBeChecked();

    // "Select all" takes only what may be removed.
    await user.click(screen.getByLabelText('Select all worktrees'));
    await user.click(screen.getByLabelText('Select all worktrees'));
    expect(screen.getByRole('button', { name: 'Force remove (1)' })).toBeInTheDocument();

    apiMock.removeWorktree.mockClear();
    apiMock.removeWorktree.mockResolvedValueOnce({ worktrees: [main, other] });
    await user.click(screen.getByRole('button', { name: 'Force remove (1)' }));
    await waitFor(() => expect(apiMock.removeWorktree.mock.calls).toEqual([['r1', '/repos/dirty', true]]));

    // The session has ended, and the row does not come back selected.
    await waitFor(() => expect(screen.getByLabelText('Select worktree feature/other')).not.toBeChecked());
    expect(screen.getByText('Select all')).toBeInTheDocument();
  });

  it('shows no bulk bar when every linked worktree has a live session', async () => {
    await renderWorktrees([main, { ...clean, session: liveSession }]);
    expect(screen.queryByLabelText('Select all worktrees')).not.toBeInTheDocument();
  });

  it('force-removes every selected worktree, one request at a time', async () => {
    const user = userEvent.setup();
    await renderWorktrees([clean, other, dirty]);
    apiMock.removeWorktree
      .mockResolvedValueOnce({ worktrees: [other, dirty] })
      .mockResolvedValueOnce({ worktrees: [dirty] })
      .mockResolvedValueOnce({ worktrees: [] });

    await user.click(screen.getByLabelText('Select all worktrees'));
    await user.click(screen.getByRole('button', { name: 'Force remove (3)' }));

    await waitFor(() => expect(apiMock.removeWorktree).toHaveBeenCalledTimes(3));
    expect(apiMock.removeWorktree.mock.calls).toEqual([
      ['r1', '/repos/clean', true],
      ['r1', '/repos/other', true],
      ['r1', '/repos/dirty', true],
    ]);
    expect(confirmMock).toHaveBeenLastCalledWith(expect.objectContaining({
      title: 'Force Remove Worktrees',
      description: expect.stringContaining('permanently discarded'),
      variant: 'destructive',
    }));
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith('Removed 3 worktrees'));
  });

  it('keeps failed worktrees selected after a plain remove so they can be forced', async () => {
    const user = userEvent.setup();
    await renderWorktrees([clean, dirty]);
    apiMock.removeWorktree
      .mockResolvedValueOnce({ worktrees: [dirty] })
      .mockRejectedValueOnce(new Error('contains modified files'));

    await user.click(screen.getByLabelText('Select worktree feature/clean'));
    await user.click(screen.getByLabelText('Select worktree feature/dirty'));
    await user.click(screen.getByRole('button', { name: 'Remove (2)' }));

    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith(
      'Failed to remove 1: feature/dirty (contains modified files)',
    ));
    expect(apiMock.removeWorktree.mock.calls).toEqual([
      ['r1', '/repos/clean', false],
      ['r1', '/repos/dirty', false],
    ]);
    expect(toastMock.success).toHaveBeenCalledWith('Removed 1 worktree');
    expect(screen.queryByText('feature/clean')).not.toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Force remove (1)' })).toBeInTheDocument();
    expect(screen.getByLabelText('Select worktree feature/dirty')).toBeChecked();
  });

  it('removes nothing when the confirmation is cancelled', async () => {
    const user = userEvent.setup();
    await renderWorktrees([clean, other]);
    confirmMock.mockResolvedValueOnce(false);

    await user.click(screen.getByLabelText('Select worktree feature/clean'));
    await user.click(screen.getByRole('button', { name: 'Force remove (1)' }));

    await waitFor(() => expect(confirmMock).toHaveBeenCalled());
    expect(apiMock.removeWorktree).not.toHaveBeenCalled();
    expect(screen.getByText('1 selected')).toBeInTheDocument();
  });
});

describe('bulkRemoveDescription', () => {
  const clean = makeWorktree({ path: '/repos/clean', branch: 'feature/clean' });
  const dirty = makeWorktree({ path: '/repos/dirty', branch: 'feature/dirty', uncommittedChanges: 1 });
  const locked = makeWorktree({ path: '/repos/locked', branch: 'feature/locked', locked: true });

  it.each([
    { name: 'plain, all clean', targets: [clean], force: false, expected: 'Remove 1 worktree? Branches are not deleted.' },
    { name: 'plain, some need force', targets: [clean, dirty], force: false, expected: 'Remove 2 worktrees? 1 with uncommitted changes or a lock will be skipped — use Force remove for those. Branches are not deleted.' },
    { name: 'force, all clean', targets: [clean], force: true, expected: 'Force-remove 1 worktree? Branches are not deleted.' },
    { name: 'force, one at risk', targets: [clean, dirty], force: true, expected: 'Force-remove 2 worktrees? 1 of them has uncommitted changes or is locked — that work will be permanently discarded. Branches are not deleted.' },
    { name: 'force, several at risk', targets: [dirty, locked], force: true, expected: 'Force-remove 2 worktrees? 2 of them have uncommitted changes or are locked — that work will be permanently discarded. Branches are not deleted.' },
  ])('$name', ({ targets, force, expected }) => {
    expect(bulkRemoveDescription(targets, force)).toBe(expected);
  });
});

describe('removeWorktreesInBulk', () => {
  it('continues past a failure and reports the last good worktree list', async () => {
    const a = makeWorktree({ path: '/repos/a', branch: 'a' });
    const b = makeWorktree({ path: '/repos/b', branch: 'b' });
    const c = makeWorktree({ path: '/repos/c', branch: 'c' });
    apiMock.removeWorktree
      .mockResolvedValueOnce({ worktrees: [b, c] })
      .mockRejectedValueOnce(new Error('locked'))
      .mockResolvedValueOnce({ worktrees: [b] });

    const result = await removeWorktreesInBulk('r1', [a, b, c], false);

    expect(result).toEqual({
      removed: 2,
      failures: [{ path: '/repos/b', label: 'b', message: 'locked' }],
      worktrees: [b],
    });
  });

  it('reports no worktree list when every removal fails', async () => {
    apiMock.removeWorktree.mockRejectedValue(new Error('nope'));
    const result = await removeWorktreesInBulk('r1', [makeWorktree({ path: '/repos/a', branch: 'a' })], true);
    expect(result.removed).toBe(0);
    expect(result.worktrees).toBeNull();
  });
});
