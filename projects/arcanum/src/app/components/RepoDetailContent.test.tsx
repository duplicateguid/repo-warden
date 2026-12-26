import { mkdirSync } from 'node:fs';
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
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
import type { PRDisplayFields } from '../api/client';
import type { Repository, WorktreeInfo } from './RepoCard';

const { apiMock, confirmMock, toastMock, childMockState } = vi.hoisted(() => ({
  apiMock: {
    listWorktrees: vi.fn(),
    pullRepo: vi.fn(),
    syncRepo: vi.fn(),
    removeWorktree: vi.fn(),
    pruneWorktrees: vi.fn(),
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

vi.mock('../api/client', () => ({
  api: apiMock,
}));

vi.mock('@loom/ui/confirm-dialog', () => ({
  useConfirmDialog: () => [<div data-testid="confirm-dialog" key="confirm-dialog" />, confirmMock],
}));

vi.mock('sonner', () => ({
  toast: toastMock,
}));

vi.mock('./PRBadge', () => ({
  PRBadge: ({ branch }: { branch: string }) => <span data-testid="pr-badge">PR for {branch}</span>,
}));

vi.mock('./XTerminal', () => ({
  default: ({ repoPath, visible, initialCommand, commandKey }: { repoPath: string; visible: boolean; initialCommand?: string; commandKey?: number }) => (
    <div data-testid="x-terminal">
      terminal {repoPath} {visible ? 'visible' : 'hidden'} {initialCommand} {commandKey}
    </div>
  ),
}));
vi.mock('./GolemStatsPanel', () => ({ GolemStatsPanel: () => <div data-testid="golem-stats" /> }));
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

function prDisplayFields(overrides: Partial<PRDisplayFields> = {}): PRDisplayFields {
  return {
    review_decision: true,
    ci_status: true,
    diff_stats: true,
    age: true,
    target_branch: true,
    draft: true,
    ...overrides,
  };
}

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

function renderRepoDetail(repo: Repository, initialTab = 'overview') {
  function Harness() {
    const [activeTab, setActiveTab] = useState(initialTab);
    return (
      <RepoDetailContent
        repo={repo}
        activeTab={activeTab}
        onTabChange={setActiveTab}
        initialCommand="pnpm test"
        commandKey={7}
        prDisplayFields={prDisplayFields()}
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
  it('loads linked worktrees, renders badges and PR badges, and copies a worktree path', async () => {
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    const worktrees = [
      makeWorktree({ path: '/repos/arcanum', branch: 'main', isMain: true }),
      makeWorktree({ path: '/repos/feature', branch: 'feature/coverage', merged: true, status: 'ahead' }),
      makeWorktree({ path: '/repos/missing', branch: '', head: 'def5678', detached: true, prunable: true, merged: true, status: 'behind' }),
      makeWorktree({ path: '/repos/locked', branch: 'feature/locked', locked: true, status: 'conflict', uncommittedChanges: 2 }),
    ];
    apiMock.listWorktrees.mockResolvedValueOnce({ worktrees });

    render(<OverviewTab repo={makeRepo({ isGitHub: true })} prDisplayFields={prDisplayFields()} />);

    expect(await screen.findByText('Worktrees · 3')).toBeInTheDocument();
    expect(screen.getByText('Prune stale (2)')).toBeInTheDocument();
    expect(screen.getByText('feature/coverage')).toBeInTheDocument();
    expect(screen.getByText('detached @ def5678')).toBeInTheDocument();
    expect(screen.getByText('Missing')).toBeInTheDocument();
    expect(screen.getAllByText('Merged')).toHaveLength(2);
    expect(screen.getByText('Locked')).toBeInTheDocument();
    expect(screen.getByText('Conflict (2)')).toBeInTheDocument();
    expect(screen.getAllByTestId('pr-badge')).toHaveLength(2);

    await user.click(screen.getAllByTitle('Copy path')[0]);
    expect(writeText).toHaveBeenCalledWith('/repos/feature');
  });

  it('removes clean and dirty worktrees after confirmation and skips removal when cancelled', async () => {
    const user = userEvent.setup();
    const clean = makeWorktree({ path: '/repos/clean', branch: 'feature/clean' });
    const dirty = makeWorktree({ path: '/repos/dirty', branch: 'feature/dirty', locked: true, uncommittedChanges: 1 });
    apiMock.listWorktrees.mockResolvedValueOnce({ worktrees: [clean, dirty] });
    apiMock.removeWorktree
      .mockResolvedValueOnce({ worktrees: [dirty] })
      .mockResolvedValueOnce({ worktrees: [] });

    render(<OverviewTab repo={makeRepo()} />);
    await screen.findByText('feature/clean');

    await user.click(screen.getAllByTitle('Remove worktree')[0]);
    await waitFor(() => expect(apiMock.removeWorktree).toHaveBeenCalledWith('r1', '/repos/clean', false));
    expect(toastMock.success).toHaveBeenCalledWith('Removed worktree feature/clean');

    await user.click(screen.getByTitle('Remove worktree'));
    await waitFor(() => expect(apiMock.removeWorktree).toHaveBeenCalledWith('r1', '/repos/dirty', true));
    expect(confirmMock).toHaveBeenLastCalledWith(expect.objectContaining({ description: expect.stringContaining('force-removed') }));

    apiMock.listWorktrees.mockResolvedValueOnce({ worktrees: [clean] });
    confirmMock.mockResolvedValueOnce(false);
    render(<OverviewTab repo={makeRepo()} />);
    await screen.findByText('feature/clean');
    await user.click(screen.getAllByTitle('Remove worktree').at(-1)!);
    expect(apiMock.removeWorktree).toHaveBeenCalledTimes(2);
  });

  it('shows errors from remove and prune actions and handles prune success', async () => {
    const user = userEvent.setup();
    const stale = makeWorktree({ path: '/repos/stale', branch: 'feature/stale', merged: true });
    apiMock.listWorktrees.mockResolvedValue({ worktrees: [stale] });
    apiMock.removeWorktree.mockRejectedValueOnce(new Error('busy'));
    apiMock.pruneWorktrees.mockRejectedValueOnce(new Error('permission denied')).mockResolvedValueOnce({ worktrees: [] });

    render(<OverviewTab repo={makeRepo()} />);
    await screen.findByText('feature/stale');

    await user.click(screen.getByTitle('Remove worktree'));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Remove failed: busy'));

    await user.click(screen.getByRole('button', { name: /prune stale/i }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Prune failed: permission denied'));

    await user.click(screen.getByRole('button', { name: /prune stale/i }));
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith('Pruned stale worktrees'));
    expect(apiMock.pruneWorktrees).toHaveBeenCalledWith('r1');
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
  const clean = makeWorktree({ path: '/repos/clean', branch: 'feature/clean' });
  const other = makeWorktree({ path: '/repos/other', branch: 'feature/other' });
  const dirty = makeWorktree({ path: '/repos/dirty', branch: 'feature/dirty', uncommittedChanges: 3 });
  const main = makeWorktree({ path: '/repos/arcanum', branch: 'main', isMain: true });

  async function renderWorktrees(worktrees: WorktreeInfo[]) {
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
