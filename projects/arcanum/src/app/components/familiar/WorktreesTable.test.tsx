import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Session } from '../../api/client';
import {
  isPrunableWorktree,
  isSelectableWorktree,
  sortByUrgency,
  worktreeLabel,
  worktreeOrigin,
  worktreeStateDetail,
  WorktreesTable,
  type WorktreeRow,
  type WorktreesTableProps,
} from './WorktreesTable';

const session: Session = {
  id: 's-1',
  name: 'Draft the changelog',
  cwd: '/srv/demo/kite',
  status: 'busy',
  statusSince: '2026-01-12T11:00:00Z',
  startedAt: '2026-01-12T08:00:00Z',
  origin: 'claude-desktop',
};

const worktree = (over: Partial<WorktreeRow> = {}): WorktreeRow => ({
  path: '/srv/demo/kite-wt',
  branch: 'feat/tail',
  head: 'abc1234',
  isMain: false,
  isBare: false,
  detached: false,
  locked: false,
  prunable: false,
  merged: false,
  status: 'clean',
  uncommittedChanges: 0,
  ...over,
});

function show(rows: WorktreeRow[], over: Partial<WorktreesTableProps> = {}) {
  const props: WorktreesTableProps = {
    rows,
    isSelected: () => false,
    isPending: () => false,
    onToggleSelected: vi.fn(),
    onOpenTerminal: vi.fn(),
    onOpenSession: vi.fn(),
    onRemove: vi.fn(),
    ...over,
  };
  render(<WorktreesTable {...props} />);
  return props;
}

describe('worktree wording', () => {
  it.each([
    { wt: worktree(), want: 'feat/tail' },
    { wt: worktree({ branch: '', detached: true }), want: 'detached @ abc1234' },
    { wt: worktree({ branch: '' }), want: 'abc1234' },
    { wt: worktree({ branch: '', head: '' }), want: '(unknown)' },
  ])('labels $want', ({ wt, want }) => {
    expect(worktreeLabel(wt)).toBe(want);
  });

  it.each([
    { what: 'its session', wt: worktree({ session }), want: 'claude-desktop' },
    { what: "Claude's worktree folder", wt: worktree({ path: '/srv/demo/kite/.claude/worktrees/tail' }), want: 'claude' },
    { what: 'any other folder', wt: worktree(), want: 'user' },
  ])('takes the origin from $what', ({ wt, want }) => {
    expect(worktreeOrigin(wt)).toBe(want);
  });

  it.each([
    { wt: worktree(), want: 'Clean' },
    { wt: worktree({ status: '' }), want: undefined },
    { wt: worktree({ session }), want: 'Draft the changelog · Clean' },
    { wt: worktree({ session: { ...session, status: 'waiting', waitingFor: 'a reply' }, status: 'uncommitted', uncommittedChanges: 4 }), want: 'Waiting for a reply · Uncommitted (4)' },
    { wt: worktree({ prunable: true, merged: true, locked: true, status: 'diverged' }), want: 'Missing · Merged · Locked · Diverged' },
    { wt: worktree({ status: 'clean', nothingToLose: true }), want: 'Nothing to lose' },
    { wt: worktree({ status: 'clean', nothingToLose: true, pr: { number: 4, url: 'https://example.invalid/4', state: 'OPEN', isDraft: false } }), want: 'Nothing to lose · PR open' },
  ])('details $want', ({ wt, want }) => {
    expect(worktreeStateDetail(wt)).toBe(want);
  });
});

describe('sortByUrgency', () => {
  it('puts the most urgent state first, rows without a state last, and keeps ties in order', () => {
    const rows = [
      worktree({ path: 'none' }),
      worktree({ path: 'landed', state: 'landed' }),
      worktree({ path: 'parked-a', state: 'parked' }),
      worktree({ path: 'needs', state: 'needs-you' }),
      worktree({ path: 'parked-b', state: 'parked' }),
    ];
    expect(sortByUrgency(rows).map((row) => row.path)).toEqual(['needs', 'parked-a', 'parked-b', 'landed', 'none']);
    expect(rows[0].path).toBe('none');
  });
});

describe('isPrunableWorktree', () => {
  it.each([
    { what: 'a landed worktree', wt: worktree({ state: 'landed' }), want: true },
    { what: 'an orphaned worktree', wt: worktree({ state: 'orphaned' }), want: true },
    { what: 'a parked worktree', wt: worktree({ state: 'parked' }), want: false },
    { what: 'a worktree without a state', wt: worktree(), want: false },
    { what: 'a landed worktree with a live session', wt: worktree({ state: 'landed', session }), want: false },
    { what: 'the main checkout', wt: worktree({ state: 'landed', isMain: true }), want: false },
  ])('is $want for $what', ({ wt, want }) => {
    expect(isPrunableWorktree(wt)).toBe(want);
  });
});

describe('isSelectableWorktree', () => {
  it.each([
    { what: 'a linked worktree', wt: worktree(), want: true },
    { what: 'a worktree with a live session', wt: worktree({ session }), want: false },
    { what: 'the main checkout', wt: worktree({ isMain: true }), want: false },
  ])('is $want for $what', ({ wt, want }) => {
    expect(isSelectableWorktree(wt)).toBe(want);
  });
});

describe('WorktreesTable', () => {
  beforeEach(() => {
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: vi.fn().mockResolvedValue(undefined) } });
  });
  afterEach(() => vi.useRealTimers());

  it('keeps the same cells in every row, with or without state, upstream or pull request', () => {
    show([
      worktree({ state: 'active', session, ahead: 3, behind: 0, stateSince: '2026-01-12T11:00:00Z' }),
      worktree({ path: '/srv/demo/kite-old' }),
    ]);
    const [, first, second] = screen.getAllByRole('row');
    expect(within(first).getAllByRole('cell')).toHaveLength(7);
    expect(within(second).getAllByRole('cell')).toHaveLength(7);
    expect(within(first).getByRole('img', { name: '3 ahead, 0 behind' })).toHaveTextContent('↑3 ↓0');
    // No state yet: no glyph, and a dash where a value would be.
    expect(within(second).queryByRole('img')).not.toBeInTheDocument();
    expect(within(second).getAllByText('—')).toHaveLength(3);
  });

  it('offers no checkbox and no removal for a worktree with a live session', () => {
    const held = worktree({ path: '/srv/demo/held', branch: 'feat/held', session });
    show([worktree(), held], { isSelected: () => true });

    const row = screen.getByRole('row', { name: /feat\/held/ });
    expect(within(row).queryByRole('checkbox')).not.toBeInTheDocument();
    expect(within(row).queryByRole('button', { name: /^Remove/ })).not.toBeInTheDocument();
    expect(within(row).getByRole('button', { name: 'Open: feat/held' })).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: 'Select worktree feat/tail' })).toBeInTheDocument();
  });

  it('selects, and disables a row while its removal is in flight', () => {
    const gone = worktree({ path: '/srv/demo/gone', branch: 'feat/gone' });
    const props = show([worktree(), gone], { isSelected: (row) => row === gone, isPending: (row) => row === gone });

    expect(screen.getByRole('checkbox', { name: 'Select worktree feat/gone' })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: 'Select worktree feat/gone' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Remove: feat/gone' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Open terminal: feat/gone' })).toBeEnabled();
    expect(screen.getByRole('row', { name: /feat\/gone/ })).toHaveAttribute('data-selected');

    fireEvent.click(screen.getByRole('checkbox', { name: 'Select worktree feat/tail' }));
    expect(props.onToggleSelected).toHaveBeenCalledWith(expect.objectContaining({ path: '/srv/demo/kite-wt' }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove: feat/tail' }));
    expect(props.onRemove).toHaveBeenCalledWith(expect.objectContaining({ path: '/srv/demo/kite-wt' }));
  });

  it('shows the copied tick for a moment after copying a path', () => {
    vi.useFakeTimers();
    show([worktree()]);
    const copy = screen.getByRole('button', { name: 'Copy path: /srv/demo/kite-wt' });
    const icon = () => copy.querySelector('svg')?.getAttribute('class') ?? '';

    fireEvent.click(copy);
    fireEvent.click(copy);
    expect(navigator.clipboard.writeText).toHaveBeenCalledTimes(2);
    expect(icon()).toContain('arc-accent-green');
    act(() => { vi.advanceTimersByTime(1500); });
    expect(icon()).not.toContain('arc-accent-green');
  });
});
