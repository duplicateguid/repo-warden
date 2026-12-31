import { describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { DndProvider } from 'react-dnd';
import { HTML5Backend } from 'react-dnd-html5-backend';
import type { Repository, RepoCardProps } from './RepoCard';
import { RepoCardTarot, sickLevel, tarotInk, tarotTitle } from './RepoCardTarot';
import { RepoSigil } from './RepoSigil';
import { AppearanceProvider } from '../context/AppearanceContext';
import { RepoLabelsProvider } from '../context/RepoLabelsContext';

vi.mock('../api/client', () => ({
  api: {
    openRepoInEditor: vi.fn().mockResolvedValue({ editor: 'code' }),
    getConfig: vi.fn().mockResolvedValue({}),
    updateConfig: vi.fn().mockResolvedValue(undefined),
    getRepoLabels: vi.fn().mockResolvedValue({ labelled: { custom: '', suggested: 'the builder' } }),
  },
}));

vi.mock('./PRBadge', () => ({
  PRBadge: () => <span data-testid="pr-badge" />,
  defaultPRDisplayFields: {},
}));

const OPEN_DETAILS = 'Open arcanum details';
const CYAN_INK = 'text-[var(--arc-accent-cyan)]';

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

function renderCard(repo: Repository, props: Partial<RepoCardProps> = {}) {
  const onAction = vi.fn();
  const view = render(
    <DndProvider backend={HTML5Backend}>
      <AppearanceProvider>
        <RepoCardTarot repo={repo} index={0} onAction={onAction} moveRepo={vi.fn()} {...props} />
      </AppearanceProvider>
    </DndProvider>,
  );
  return { ...view, onAction };
}

describe('RepoCardTarot for a repository that cannot be read', () => {
  it('says why', () => {
    renderCard(makeRepo({ status: 'unreadable', error: 'git status: stopped after 30s' }));
    expect(screen.getByText('cannot be read').closest('[title]')).toHaveAttribute('title', 'git status: stopped after 30s');
  });
});

describe('tarotTitle', () => {
  it.each<[string, boolean, boolean, string]>([
    ['clean', false, false, 'The Still'],
    ['uncommitted', false, false, 'The Unwritten'],
    ['ahead', false, false, 'The Herald'],
    ['behind', false, false, 'The Wanderer'],
    ['diverged', false, false, 'The Crossroads'],
    ['conflict', false, false, 'The Tower'],
    ['unreadable', false, false, 'The Silent'],
    ['mystery', false, false, 'The Veiled'],
    ['behind', true, false, 'The Sleeper'],
    ['behind', true, true, 'The Wheel'],
    ['clean', false, true, 'The Wheel'],
  ])('status %s frozen=%s loading=%s is %s', (status, frozen, loading, expected) => {
    expect(tarotTitle(status, frozen, loading)).toBe(expected);
  });
});

const summary = (critical: number, high: number) => ({ critical, high, medium: 4, low: 1, negligible: 0, total: critical + high + 5 });

describe('sickLevel', () => {
  it.each<[string, ReturnType<typeof summary> | undefined, string | undefined]>([
    ['no scan', undefined, undefined],
    ['only medium and low', summary(0, 0), undefined],
    ['a high', summary(0, 1), 'high'],
    ['a critical', summary(1, 0), 'critical'],
    ['both', summary(2, 3), 'critical'],
  ])('%s', (_name, value, expected) => {
    expect(sickLevel(value)).toBe(expected);
  });
});

describe('sick titles and ink', () => {
  it('names a sick card over its git status, but not over frozen or syncing', () => {
    expect(tarotTitle('conflict', false, false, 'high')).toBe('The Ailing');
    expect(tarotTitle('clean', false, false, 'critical')).toBe('The Afflicted');
    expect(tarotTitle('clean', true, false, 'critical')).toBe('The Sleeper');
    expect(tarotTitle('clean', false, true, 'critical')).toBe('The Wheel');
  });

  it('inks a sick card orange for high and red for critical', () => {
    expect(tarotInk('clean', false, false, 'high')).toBe('text-[var(--arc-accent-orange)]');
    expect(tarotInk('clean', false, false, 'critical')).toBe('text-[var(--arc-accent-red)]');
    expect(tarotInk('clean', true, false, 'critical')).toBe(CYAN_INK);
  });
});

describe('sick cards', () => {
  it('gives a card with a high vulnerability a fever', () => {
    const { container } = renderCard(makeRepo({ securitySummary: summary(0, 3) }));

    expect(container.querySelector('[data-repo-card]')).toHaveAttribute('data-sick', 'high');
    expect(screen.getByTestId('fever-overlay')).toBeInTheDocument();
    expect(screen.queryAllByTestId('fever-scorch')).toHaveLength(0);
    expect(screen.getByText('The Ailing')).toBeInTheDocument();
    expect(screen.getByLabelText('High vulnerabilities')).toBeInTheDocument();
  });

  it('makes a card with a critical vulnerability sicker: scorch marks and more sweat', () => {
    const high = renderCard(makeRepo({ securitySummary: summary(0, 1) }));
    const highBeads = screen.getAllByTestId('fever-bead').length;
    high.unmount();
    const { container } = renderCard(makeRepo({ securitySummary: summary(1, 0) }), { isPinned: true });

    expect(container.querySelector('[data-repo-card]')).toHaveAttribute('data-sick', 'critical');
    expect(screen.getAllByTestId('fever-scorch').length).toBeGreaterThan(0);
    expect(screen.getAllByTestId('fever-bead').length).toBeGreaterThan(highBeads);
    expect(screen.getByText('The Afflicted')).toBeInTheDocument();
    expect(screen.getByLabelText('Critical vulnerabilities')).toBeInTheDocument();
    expect(screen.queryByLabelText('Pinned')).not.toBeInTheDocument();
  });

  it('shows only the frost on a frozen card that is also sick', () => {
    const { container } = renderCard(makeRepo({ securitySummary: summary(2, 2) }), { isFrozen: true });

    expect(container.querySelector('[data-repo-card]')).not.toHaveAttribute('data-sick');
    expect(screen.queryByTestId('fever-overlay')).not.toBeInTheDocument();
    expect(screen.getByTestId('frost-overlay')).toBeInTheDocument();
  });

  it('leaves a card without high or critical vulnerabilities alone', () => {
    const { container } = renderCard(makeRepo({ securitySummary: summary(0, 0) }));

    expect(container.querySelector('[data-repo-card]')).not.toHaveAttribute('data-sick');
    expect(screen.queryByTestId('fever-overlay')).not.toBeInTheDocument();
  });
});

describe('tarotInk', () => {
  it('follows git status when neither frozen nor syncing', () => {
    expect(tarotInk('clean', false, false)).toBe('text-[var(--arc-accent-green)]');
    expect(tarotInk('conflict', false, false)).toBe('text-[var(--arc-accent-red)]');
    expect(tarotInk('mystery', false, false)).toBe('text-[var(--arc-text-secondary)]');
  });

  it('turns cyan when frozen or syncing', () => {
    expect(tarotInk('conflict', true, false)).toBe(CYAN_INK);
    expect(tarotInk('clean', false, true)).toBe(CYAN_INK);
  });
});

describe('RepoSigil', () => {
  it('draws the same shape for the same name and a different one for another', () => {
    const a = render(<RepoSigil name="arcanum" />).container.innerHTML;
    const b = render(<RepoSigil name="arcanum" />).container.innerHTML;
    const c = render(<RepoSigil name="golem" />).container.innerHTML;
    expect(a).toBe(b);
    expect(a).not.toBe(c);
  });

  it('dashes and spins the outer ring only while spinning', () => {
    const still = render(<RepoSigil name="arcanum" />).container.querySelector('circle');
    const spinning = render(<RepoSigil name="arcanum" spinning />).container.querySelector('circle');
    expect(still).not.toHaveAttribute('stroke-dasharray');
    expect(spinning).toHaveAttribute('stroke-dasharray', '14 10');
    expect(spinning?.getAttribute('class')).toContain('animate-spin');
  });
});

describe('RepoCardTarot', () => {
  it('shows the name, sigil, state title, branch, last pull, numeral and version', () => {
    const { container } = renderCard(makeRepo(), { ordinal: 4 });
    expect(screen.getByRole('heading', { name: 'arcanum' })).toBeInTheDocument();
    expect(screen.getByTestId('repo-sigil')).toBeInTheDocument();
    expect(screen.getByText('The Still')).toBeInTheDocument();
    expect(screen.getByText('main')).toBeInTheDocument();
    expect(screen.getByText('· 1h ago')).toBeInTheDocument();
    expect(screen.getAllByText('IV')).toHaveLength(2);
    expect(screen.getByText('v1.2.3')).toBeInTheDocument();
    expect(container.querySelector('[data-repo-card="r1"]')).toHaveAttribute('data-card-style', 'tarot');
  });

  it('shows one state glyph and the count on the worktree chip', () => {
    renderCard(makeRepo({ worktreeState: 'at-risk', worktreeCount: 2 }));
    const chip = screen.getByTitle('2 linked worktrees; most urgent: At risk');
    expect(within(chip).getAllByRole('img')).toHaveLength(1);
    expect(within(chip).getByRole('img', { name: 'At risk' })).toBeInTheDocument();
    expect(chip).toHaveTextContent('2');
  });

  it('omits the numeral when no position is given', () => {
    renderCard(makeRepo());
    expect(screen.queryByText('I')).not.toBeInTheDocument();
  });

  it('opens the detail pane from the card', async () => {
    const { onAction } = renderCard(makeRepo());
    await userEvent.click(screen.getByRole('button', { name: OPEN_DETAILS }));
    expect(onAction).toHaveBeenCalledWith('r1', 'detail');
  });

  it('stacks the detail button above the frame and below the action rows', () => {
    renderCard(makeRepo());
    const detail = screen.getByRole('button', { name: OPEN_DETAILS });
    expect(detail).toHaveClass('z-[1]');
    expect(detail.nextElementSibling).not.toHaveClass('z-10');
    expect(screen.getByRole('button', { name: 'Sync: fetch, rebase & push' }).closest('.z-10')).not.toBeNull();
  });

  it('runs sync, terminal, pin and freeze actions', async () => {
    const { onAction } = renderCard(makeRepo());
    await userEvent.click(screen.getByRole('button', { name: 'Sync: fetch, rebase & push' }));
    await userEvent.click(screen.getByRole('button', { name: 'Open in terminal' }));
    await userEvent.click(screen.getByRole('button', { name: 'Pin to top' }));
    await userEvent.click(screen.getByRole('button', { name: 'Freeze (exclude from auto-sync)' }));
    expect(onAction.mock.calls).toEqual([['r1', 'sync'], ['r1', 'terminal'], ['r1', 'pin'], ['r1', 'freeze']]);
  });

  it('shows counts, the pull action and the HTTPS chip for a repo that needs attention', async () => {
    const { onAction } = renderCard(makeRepo({ status: 'behind', behind: 3, ahead: 2, uncommittedChanges: 5, remoteProtocol: 'https' }));
    expect(screen.getByText('The Wanderer')).toBeInTheDocument();
    expect(screen.getByText('3↓')).toBeInTheDocument();
    expect(screen.getByText('2↑')).toBeInTheDocument();
    expect(screen.getByText('5 Δ')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Git pull' })).toBeInTheDocument();
    await userEvent.click(screen.getByTitle('Click to switch to SSH'));
    expect(onAction).toHaveBeenCalledWith('r1', 'switch-to-ssh');
  });

  it('marks a pinned card for the gilt rim, with a gold numeral', () => {
    const { container } = renderCard(makeRepo(), { isPinned: true, ordinal: 1 });
    expect(container.querySelector('[data-repo-card]')).toHaveAttribute('data-pinned');
    expect(screen.getAllByText('I')[0].parentElement?.className).toContain('text-[var(--arc-accent-gold)]');
    expect(screen.getByLabelText('Pinned')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unpin' })).toHaveAttribute('aria-pressed', 'true');
  });

  it('ices over a frozen card and gives it the sleeper title', () => {
    const { container } = renderCard(makeRepo({ status: 'behind' }), { isFrozen: true });
    expect(container.querySelector('[data-repo-card]')).toHaveAttribute('data-frozen');
    expect(screen.getByTestId('frost-overlay')).toBeInTheDocument();
    expect(screen.getByTestId('repo-sigil')).not.toHaveClass('arc-sigil-breathe');
    expect(screen.getByText('The Sleeper')).toBeInTheDocument();
    expect(screen.getByLabelText('Frozen')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Frozen — click to resume auto-sync' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByTestId('repo-sigil').getAttribute('class')).toContain(CYAN_INK);
  });

  it('spins the sigil and disables sync while loading', () => {
    renderCard(makeRepo(), { isLoading: true });
    expect(screen.getByText('The Wheel')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sync: fetch, rebase & push' })).toBeDisabled();
    expect(screen.getByTestId('repo-sigil').querySelector('circle')).toHaveAttribute('stroke-dasharray', '14 10');
  });

  it('shows a sync failure and the drag handle in manual order', () => {
    renderCard(makeRepo(), { syncError: 'boom', isDndEnabled: true });
    expect(screen.getByText('sync failed')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Drag to reorder' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Pin to top' })).not.toBeInTheDocument();
  });

  it('keeps every action shown, including the ones that fade in on the Ledger card', () => {
    renderCard(makeRepo());
    expect(screen.getByRole('button', { name: 'Cantrips for arcanum' }).parentElement?.className).toContain('[&>button]:opacity-100');
  });

  it('draws the hover actions as bare icons with a wand for cantrips', () => {
    renderCard(makeRepo());
    const sync = screen.getByRole('button', { name: 'Sync: fetch, rebase & push' });
    expect(sync.className).toContain('h-6 w-6');
    expect(sync.className).not.toContain('px-2');
    expect(screen.getByRole('button', { name: 'Cantrips for arcanum' }).className).toContain('text-[var(--arc-accent-gold)]');
  });

  it('shows the PR strip only for GitHub repos', () => {
    renderCard(makeRepo({ isGitHub: true }));
    expect(screen.getByTestId('pr-badge')).toBeInTheDocument();
  });
});

describe('RepoCardTarot hover', () => {
  it('draws rays behind a sigil that breathes on hover', () => {
    renderCard(makeRepo());
    expect(screen.getByTestId('sigil-rays')).toHaveClass('arc-sigil-rays');
    expect(screen.getByTestId('sigil-rays').querySelectorAll('line')).toHaveLength(36);
    expect(screen.getByTestId('repo-sigil')).toHaveClass('arc-sigil-breathe');
  });

  it('leaves a syncing sigil to its own spin', () => {
    renderCard(makeRepo(), { isLoading: true });
    expect(screen.getByTestId('repo-sigil')).not.toHaveClass('arc-sigil-breathe');
  });

  it('is a paper face that never lifts, with the sigil in an arch', () => {
    renderCard(makeRepo());
    const card = document.querySelector('[data-card-style="tarot"]');
    expect(card).toHaveClass('arc-paper', 'arc-paper-card');
    expect(card).not.toHaveAttribute('data-pinned');
    expect(card).not.toHaveAttribute('data-frozen');
    expect(screen.queryByTestId('frost-overlay')).not.toBeInTheDocument();
    expect(card?.className).not.toMatch(/translate/);
    expect(screen.getByTestId('sigil-arch')).toContainElement(screen.getByTestId('repo-sigil'));
    expect(screen.getAllByTestId('frame-corner')).toHaveLength(4);
  });
});

describe('RepoCardTarot label chain', () => {
  function renderWithLabels(repo: Repository) {
    return render(
      <DndProvider backend={HTML5Backend}>
        <AppearanceProvider>
          <RepoLabelsProvider>
            <RepoCardTarot repo={repo} index={0} onAction={vi.fn()} moveRepo={vi.fn()} />
          </RepoLabelsProvider>
        </AppearanceProvider>
      </DndProvider>,
    );
  }

  it('shows a stored label in place of the state title, capitalised and in the state colour', async () => {
    renderWithLabels(makeRepo({ id: 'labelled' }));
    const label = await screen.findByText('The Builder');
    expect(label).toHaveAttribute('data-label-source', 'ai');
    expect(label.className).toContain(tarotInk('clean', false, false));
    expect(screen.queryByText(tarotTitle('clean', false, false))).not.toBeInTheDocument();
  });

  it('falls back to the state title for a repo with no stored label', () => {
    renderWithLabels(makeRepo());
    expect(screen.getByText(tarotTitle('clean', false, false))).toHaveAttribute('data-label-source', 'state');
  });

  it('takes its typeface from the card font variable', () => {
    const { container } = renderWithLabels(makeRepo());
    expect(container.querySelector('h3')?.parentElement?.className).toContain('var(--arc-card-font)');
  });
});
