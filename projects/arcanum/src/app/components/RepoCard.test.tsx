import { describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { DndProvider } from 'react-dnd';
import { HTML5Backend } from 'react-dnd-html5-backend';
import { RepoCard, type Repository, type WorktreeInfo } from './RepoCard';
import { AppearanceProvider } from '../context/AppearanceContext';
import { api } from '../api/client';

vi.mock('../api/client', () => ({
  api: {
    openRepoInEditor: vi.fn().mockResolvedValue({ editor: 'code' }),
    getConfig: vi.fn().mockResolvedValue({}),
    updateConfig: vi.fn().mockResolvedValue(undefined),
  },
}));

// PRBadge fetches PR data; stub it so the card renders without network.
vi.mock('./PRBadge', () => ({
  PRBadge: () => <span data-testid="pr-badge" />,
  defaultPRDisplayFields: {},
}));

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
    hasGolem: true,
    remoteUrl: 'git@github.com:o/arcanum.git',
    remoteProtocol: 'ssh',
    version: '1.2.3',
    ...overrides,
  };
}

function renderCard(repo: Repository, onAction = vi.fn()) {
  return render(
    <DndProvider backend={HTML5Backend}>
      <AppearanceProvider>
        <RepoCard repo={repo} index={0} onAction={onAction} moveRepo={vi.fn()} />
      </AppearanceProvider>
    </DndProvider>,
  );
}

type ExtraProps = Partial<{
  isPinned: boolean;
  isFrozen: boolean;
  isDndEnabled: boolean;
  isLoading: boolean;
  syncError: string;
}>;

function renderCardWith(repo: Repository, props: ExtraProps, onAction = vi.fn()) {
  return render(
    <DndProvider backend={HTML5Backend}>
      <AppearanceProvider>
        <RepoCard repo={repo} index={0} onAction={onAction} moveRepo={vi.fn()} {...props} />
      </AppearanceProvider>
    </DndProvider>,
  );
}

describe('RepoCard', () => {
  it('shows the version pill when a version is present and the toggle is on (default)', async () => {
    renderCard(makeRepo());
    expect(await screen.findByText('v1.2.3')).toBeInTheDocument();
  });

  it('does not render a version pill when the repo has no version', () => {
    renderCard(makeRepo({ version: undefined }));
    expect(screen.queryByText(/^v/)).not.toBeInTheDocument();
  });

  it('no longer renders a passive SSH protocol badge on the card', () => {
    renderCard(makeRepo({ remoteProtocol: 'ssh' }));
    expect(screen.queryByText('SSH')).not.toBeInTheDocument();
  });

  it('still renders the HTTPS switch-to-ssh control', () => {
    renderCard(makeRepo({ remoteProtocol: 'https', remoteUrl: 'https://github.com/o/arcanum.git' }));
    expect(screen.getByText('HTTPS')).toBeInTheDocument();
  });

  it('exposes the card detail control as a native button', () => {
    renderCard(makeRepo());
    const card = screen.getByRole('button', { name: /open arcanum details/i });
    expect(card.tagName).toBe('BUTTON');
    expect(card).toHaveAttribute('type', 'button');
  });

  it('triggers the detail action when the card is activated with the keyboard', async () => {
    const onAction = vi.fn();
    renderCard(makeRepo(), onAction);
    const card = screen.getByRole('button', { name: /open arcanum details/i });
    card.focus();
    await userEvent.keyboard('{Enter}');
    expect(onAction).toHaveBeenCalledWith('r1', 'detail');
  });

  it('gives icon-only action buttons accessible names and an explicit button type', () => {
    renderCard(makeRepo());
    for (const name of [/pin to top/i, /sync: fetch, rebase & push/i, /open in terminal/i]) {
      const btn = screen.getByRole('button', { name });
      expect(btn.tagName).toBe('BUTTON');
      expect(btn).toHaveAttribute('type', 'button');
    }
  });

  describe('RepoCardHandle', () => {
    it('renders a drag handle when drag-and-drop is enabled', () => {
      renderCardWith(makeRepo(), { isDndEnabled: true });
      expect(screen.getByRole('button', { name: /drag to reorder/i })).toBeInTheDocument();
      expect(screen.queryByRole('button', { name: /pin to top/i })).not.toBeInTheDocument();
    });

    it('labels the handle as Unpin when the repo is pinned', () => {
      renderCardWith(makeRepo(), { isPinned: true });
      expect(screen.getByRole('button', { name: /unpin/i })).toBeInTheDocument();
    });

    it('fires the pin action when the pin button is activated', async () => {
      const onAction = vi.fn();
      renderCardWith(makeRepo(), {}, onAction);
      await userEvent.click(screen.getByRole('button', { name: /pin to top/i }));
      expect(onAction).toHaveBeenCalledWith('r1', 'pin');
    });
  });

  describe('freeze toggle', () => {
    it('offers the freeze action and fires onAction(id, freeze)', async () => {
      const onAction = vi.fn();
      renderCardWith(makeRepo(), {}, onAction);
      const btn = screen.getByRole('button', { name: 'Freeze (exclude from auto-sync)' });
      expect(btn.className).toContain('opacity-0');
      await userEvent.click(btn);
      expect(onAction).toHaveBeenCalledWith('r1', 'freeze');
      expect(onAction).not.toHaveBeenCalledWith('r1', 'detail');
      expect(document.querySelector('[data-repo-card]')?.className).not.toContain('border-dashed');
      expect(screen.queryByText('❄ FROZEN')).not.toBeInTheDocument();
    });

    it('shows frozen styling, tab and a resume label', () => {
      renderCardWith(makeRepo(), { isFrozen: true });
      const cls = document.querySelector('[data-repo-card]')?.className;
      expect(cls).toContain('border-dashed');
      expect(cls).toContain('repeating-linear-gradient');
      expect(screen.getByText('❄ FROZEN')).toBeInTheDocument();
      const btn = screen.getByRole('button', { name: 'Frozen — click to resume auto-sync' });
      expect(btn.className).not.toContain('opacity-0');
    });

    it('keeps the gold border and adds a cyan rail when frozen and pinned', () => {
      renderCardWith(makeRepo(), { isFrozen: true, isPinned: true });
      const cls = document.querySelector('[data-repo-card]')?.className;
      expect(cls).toContain('border-[var(--arc-accent-gold)]/60');
      expect(cls).toContain('inset_3px_0_0');
      expect(cls).not.toContain('border-dashed');
    });

  });

  describe('card styling branches', () => {
    it('applies the gold pinned ring when pinned', () => {
      renderCardWith(makeRepo(), { isPinned: true });
      const card = document.querySelector('[data-repo-card]');
      expect(card?.className).toContain('ring-[var(--arc-accent-gold)]/30');
    });

    it('uses the status border with no extra ring when not pinned', () => {
      renderCard(makeRepo({ status: 'conflict' }));
      const card = document.querySelector('[data-repo-card]');
      expect(card?.className).not.toContain('ring-[var(--arc-accent-gold)]/30');
      expect(card?.className).not.toContain('ring-[var(--arc-accent-green)]/30');
    });
  });

  describe('WorktreeBadge', () => {
    const worktree = (overrides: Partial<WorktreeInfo>): WorktreeInfo => ({
      path: '/wt1', branch: 'feat', head: 'b', isMain: false, isBare: false, detached: false, locked: false,
      prunable: false, merged: false, status: 'clean', uncommittedChanges: 0, ahead: 0, behind: 0, remoteGone: false, ...overrides,
    });
    const main = worktree({ path: '/m', branch: 'main', isMain: true });

    it('is absent when there are no linked worktrees', () => {
      renderCard(makeRepo({ worktrees: [main], worktreeCount: 0 }));
      expect(screen.queryByTitle(/worktree/i)).not.toBeInTheDocument();
    });

    it.each([
      { state: 'needs-you' as const, count: 3, title: '3 linked worktrees; most urgent: Needs you', glyph: 'Needs you' },
      { state: 'landed' as const, count: 1, title: '1 linked worktree; most urgent: Landed', glyph: 'Landed' },
    ])('shows the $glyph glyph and the count from the repo list', ({ state, count, title, glyph }) => {
      renderCard(makeRepo({ worktreeState: state, worktreeCount: count }));
      const chip = screen.getByTitle(title);
      expect(within(chip).getAllByRole('img')).toHaveLength(1);
      expect(within(chip).getByRole('img', { name: glyph })).toHaveAttribute('data-state', state);
      expect(chip).toHaveTextContent(String(count));
    });

    it('counts the linked worktrees itself, without a glyph, when the repo has no state', () => {
      renderCard(makeRepo({ worktrees: [main, worktree({}), worktree({ path: '/wt2', uncommittedChanges: 3 })] }));
      const chip = screen.getByTitle('2 linked worktrees');
      expect(chip).toHaveTextContent('2');
      expect(within(chip).queryByRole('img')).not.toBeInTheDocument();
    });
  });

  describe('RepoActions', () => {
    it('hides the pull button for a clean repo', () => {
      renderCard(makeRepo({ status: 'clean' }));
      expect(screen.queryByRole('button', { name: /git pull/i })).not.toBeInTheDocument();
    });

    it('shows the pull button for a non-clean repo and fires the action', async () => {
      const onAction = vi.fn();
      renderCard(makeRepo({ status: 'behind' }), onAction);
      await userEvent.click(screen.getByRole('button', { name: /git pull/i }));
      expect(onAction).toHaveBeenCalledWith('r1', 'pull');
    });

    it('shows the amend button for an unprotected branch with local changes', async () => {
      const onAction = vi.fn();
      renderCard(makeRepo({ branch: 'feature/x', uncommittedChanges: 2 }), onAction);
      await userEvent.click(screen.getByRole('button', { name: /amend last commit/i }));
      expect(onAction).toHaveBeenCalledWith('r1', 'amend');
    });

    it('hides the amend button on a protected branch', () => {
      renderCard(makeRepo({ branch: 'main', uncommittedChanges: 2 }));
      expect(screen.queryByRole('button', { name: /amend last commit/i })).not.toBeInTheDocument();
    });

    it('fires sync and terminal actions', async () => {
      const onAction = vi.fn();
      renderCard(makeRepo(), onAction);
      await userEvent.click(screen.getByRole('button', { name: /sync: fetch, rebase & push/i }));
      await userEvent.click(screen.getByRole('button', { name: /open in terminal/i }));
      expect(onAction).toHaveBeenCalledWith('r1', 'sync');
      expect(onAction).toHaveBeenCalledWith('r1', 'terminal');
    });

    it.each([true, false])('never offers an AI assistant action (isGitHub=%s)', (isGitHub) => {
      renderCard(makeRepo({ isGitHub }));
      expect(screen.queryByRole('button', { name: /copilot/i })).not.toBeInTheDocument();
    });
  });
});

describe('RepoCard for a repository that cannot be read', () => {
  it('says so instead of showing it as clean', () => {
    renderCard(makeRepo({ status: 'unreadable', branch: 'unknown', error: 'git status: stopped after 30s' }));
    expect(screen.getByTitle('Cannot be read')).toBeInTheDocument();
    expect(screen.getByText('cannot be read').closest('[title]')).toHaveAttribute('title', 'git status: stopped after 30s');
    expect(screen.queryByTitle('Clean')).not.toBeInTheDocument();
  });

  it('has no note when nothing is wrong', () => {
    renderCard(makeRepo());
    expect(screen.queryByText('cannot be read')).not.toBeInTheDocument();
  });
});

describe('RepoCard editor', () => {
  it('opens the repository in the editor without opening the card', async () => {
    const onAction = vi.fn();
    render(
      <AppearanceProvider>
        <DndProvider backend={HTML5Backend}>
          <RepoCard repo={makeRepo()} ordinal={1} index={0} moveRepo={vi.fn()} onAction={onAction} onPRLoaded={vi.fn()} />
        </DndProvider>
      </AppearanceProvider>,
    );
    await userEvent.click(screen.getByRole('button', { name: 'Open in editor' }));
    expect(api.openRepoInEditor).toHaveBeenCalledWith('r1');
    expect(onAction).not.toHaveBeenCalled();
  });
});
