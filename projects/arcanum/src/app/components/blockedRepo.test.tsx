import { describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { DndProvider } from 'react-dnd';
import { HTML5Backend } from 'react-dnd-html5-backend';
import type { RepoCardProps, Repository } from './RepoCard';
import type { SyncBlock, SyncBlockReason } from '../api/client';
import { RepoCard } from './RepoCard';
import { RepoCardTarot } from './RepoCardTarot';
import { SyncBlockPanel } from './SyncBlockPanel';
import { AppearanceProvider } from '../context/AppearanceContext';
import { FIXTURE_REPO } from '../skins/fixtureRepo';

vi.mock('../api/client', () => ({
  api: { getConfig: vi.fn().mockResolvedValue({}), updateConfig: vi.fn().mockResolvedValue(undefined) },
}));
vi.mock('./PRBadge', () => ({ PRBadge: () => null, defaultPRDisplayFields: {} }));

const BAND = "Can't sync";

function blockedRepo(block: Partial<SyncBlock> = {}, repo: Partial<Repository> = {}): Repository {
  return {
    ...FIXTURE_REPO,
    status: 'uncommitted',
    uncommittedChanges: 5,
    behind: 4,
    syncBlocked: {
      reason: 'uncommitted', branch: 'main', detail: 'the whole story', files: ['src/one.ts', 'two.ts', 'three.ts'], fileCount: 5,
      since: new Date(Date.now() - 2 * 3_600_000).toISOString(), ...block,
    },
    ...repo,
  };
}

describe.each([['Ledger', RepoCard], ['Tarot', RepoCardTarot]] as const)('a blocked repository on the %s card', (_name, Card) => {
  const card = (repo: Repository, props: Partial<RepoCardProps> = {}) => (
    <DndProvider backend={HTML5Backend}>
      <AppearanceProvider>
        <Card repo={repo} index={0} onAction={vi.fn()} moveRepo={vi.fn()} {...props} />
      </AppearanceProvider>
    </DndProvider>
  );
  const root = (container: HTMLElement) => container.querySelector('[data-repo-card]')!;

  it('says so in words, with the files, what to do and since when', () => {
    const { container } = render(card(blockedRepo()));

    expect(screen.getByTestId('blocked-band')).toHaveTextContent(BAND);
    expect(screen.getByText('5 uncommitted changes')).toBeInTheDocument();
    expect(screen.getAllByTestId('blocked-file').map((f) => f.textContent)).toEqual(['src/one.ts', 'two.ts']);
    expect(screen.getByText('+3 more')).toBeInTheDocument();
    expect(screen.getByText('Commit or discard, then sync')).toBeInTheDocument();
    expect(screen.getByText('Blocked 2h ago')).toBeInTheDocument();
    expect(root(container)).toHaveAttribute('data-blocked');
  });

  it.each<[SyncBlockReason, string]>([
    ['in-the-way', '5 files in the way'],
    ['hidden', '5 files hidden from git'],
    ['partial', '5 files half-updated'],
  ])('gives the reason %s', (reason, headline) => {
    render(card(blockedRepo({ reason })));
    expect(screen.getByText(headline)).toBeInTheDocument();
  });

  it('describes the block on the button that opens the card', () => {
    render(card(blockedRepo()));
    expect(screen.getByRole('button', { name: /open fixture-repo details/i }))
      .toHaveAccessibleDescription(`${BAND}: 5 uncommitted changes. Commit or discard, then sync.`);
  });

  it('stays marked when the changes are gone, without the files', () => {
    render(card(blockedRepo({}, { status: 'behind', uncommittedChanges: 0 })));
    expect(screen.getByTestId('blocked-band')).toBeInTheDocument();
    expect(screen.getByText('The changes are gone')).toBeInTheDocument();
    expect(screen.getByText('Sync to clear this')).toBeInTheDocument();
    expect(screen.queryByTestId('blocked-file')).not.toBeInTheDocument();
  });

  it('cuts long paths to the width of the card', () => {
    const path = `${'folder/'.repeat(20)}${'n'.repeat(120)}.ts`;
    render(card(blockedRepo({ files: [path], fileCount: 1 })));
    const file = screen.getByTestId('blocked-file');
    expect(file).toHaveTextContent(path);
    expect(file).toHaveClass('min-w-0', 'max-w-full');
    for (const part of file.children) expect(part).toHaveClass('truncate');
  });

  it('names the branch when another one is checked out', () => {
    render(card(blockedRepo({ branch: 'feat/other' })));
    expect(screen.getByText('Blocked 2h ago on feat/other')).toBeInTheDocument();
  });

  it('looks blocked also when it is pinned, frozen or vulnerable', () => {
    const securitySummary = { critical: 1, high: 0, medium: 0, low: 0, negligible: 0, total: 1 };
    const { container } = render(card(blockedRepo({}, { securitySummary }), { isPinned: true, isFrozen: true }));
    expect(screen.getByTestId('blocked-band')).toBeInTheDocument();
    expect(root(container)).not.toHaveAttribute('data-frozen');
    expect(root(container)).not.toHaveAttribute('data-sick');
  });

  it('clears once the repository comes back without the block', () => {
    const { container, rerender } = render(card(blockedRepo()));
    rerender(card({ ...FIXTURE_REPO }));
    expect(screen.queryByText(BAND)).not.toBeInTheDocument();
    expect(root(container)).not.toHaveAttribute('data-blocked');
    expect(screen.getByRole('button', { name: /open fixture-repo details/i })).not.toHaveAttribute('aria-describedby');
  });

  it('keeps the Sync action', async () => {
    const onAction = vi.fn();
    render(card(blockedRepo(), { onAction }));
    await userEvent.click(screen.getByRole('button', { name: /^sync/i }));
    expect(onAction).toHaveBeenCalledWith('fixture', 'sync');
  });
});

describe('the Ledger card of a blocked repository', () => {
  it('has no hover tint, on which its red headline would not be readable', () => {
    const { container } = render(
      <DndProvider backend={HTML5Backend}>
        <RepoCard repo={blockedRepo()} index={0} onAction={vi.fn()} moveRepo={vi.fn()} />
      </DndProvider>,
    );
    expect(container.querySelector('[data-repo-card]')!.className).not.toContain('hover:bg-');
  });
});

describe('the arch of a blocked Tarot card', () => {
  it.each([[false, 'blocked-lock', 'repo-sigil'], [true, 'repo-sigil', 'blocked-lock']])('while syncing is %s shows %s', (isLoading, shown, hidden) => {
    render(
      <DndProvider backend={HTML5Backend}>
        <RepoCardTarot repo={blockedRepo()} index={0} onAction={vi.fn()} moveRepo={vi.fn()} isLoading={isLoading} />
      </DndProvider>,
    );
    expect(screen.getByTestId(shown)).toBeInTheDocument();
    expect(screen.queryByTestId(hidden)).not.toBeInTheDocument();
    expect(screen.getByText('· 4 behind')).toBeInTheDocument();
    expect(screen.queryByText('4↓')).not.toBeInTheDocument();
  });
});

describe('SyncBlockPanel', () => {
  it('shows the whole detail, every file it has and how many more', () => {
    render(<SyncBlockPanel repo={blockedRepo()} />);
    const panel = screen.getByRole('region', { name: BAND });
    expect(within(panel).getByText('the whole story')).toBeInTheDocument();
    expect(within(panel).getAllByRole('listitem').map((li) => li.textContent)).toEqual(['src/one.ts', 'two.ts', 'three.ts', 'and 2 more']);
    expect(within(panel).getByText('Blocked 2h ago')).toBeInTheDocument();
  });

  it.each([[5, false], [0, true]])('with %i uncommitted changes marks the detail and files as past: %s', (uncommittedChanges, past) => {
    render(<SyncBlockPanel repo={blockedRepo({}, { uncommittedChanges })} />);
    const label = screen.queryByText('When the sync stopped:');
    expect(label !== null).toBe(past);
    if (label) expect(label.compareDocumentPosition(screen.getByText('the whole story'))).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  });

  it('shows no list without files, and nothing for a repository that can be synced', () => {
    const { container, rerender } = render(<SyncBlockPanel repo={blockedRepo({ files: [], fileCount: 0 })} />);
    expect(screen.queryByRole('list')).not.toBeInTheDocument();
    rerender(<SyncBlockPanel repo={FIXTURE_REPO} />);
    expect(container).toBeEmptyDOMElement();
  });
});
