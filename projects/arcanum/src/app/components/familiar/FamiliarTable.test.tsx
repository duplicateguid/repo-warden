import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import type { FamiliarListProps } from '../../views/useFamiliars';
import { FAMILIAR_TEXT, FamiliarTable, familiarStatus } from './FamiliarTable';
import type { FamiliarGroupBy } from './familiarRows';

const { rows, unattached } = FIXTURE_FAMILIARS;
const PRUNE_KITE = 'Prune: paper-kite';
const PRUNE_LANTERN = 'Prune: lantern-service';

function props(over: Partial<FamiliarListProps> = {}): FamiliarListProps {
  return {
    rows,
    unattached,
    allRows: [...rows, ...unattached],
    groupBy: 'repo',
    totalCount: rows.length + unattached.length,
    available: true,
    loading: false,
    error: '',
    onRetry: vi.fn(),
    actions: { onOpenTerminal: vi.fn(), onOpenSession: vi.fn(), onRemove: vi.fn(), onPrune: vi.fn() },
    ...over,
  };
}

describe('FamiliarTable', () => {
  it('offers Prune in the heading of each repository with something to prune', () => {
    const all = props();
    render(<FamiliarTable {...all} />);

    const kite = within(screen.getByRole('rowgroup', { name: 'paper-kite' })).getByRole('button', { name: PRUNE_KITE });
    expect(kite).toHaveTextContent('Prune (1)');
    expect(kite.closest('th')).toHaveClass('arc-table-group-cell');
    fireEvent.click(kite);
    expect(all.actions.onPrune).toHaveBeenCalledWith('repo-kite', 'paper-kite');

    fireEvent.click(screen.getByRole('button', { name: PRUNE_LANTERN }));
    expect(all.actions.onPrune).toHaveBeenLastCalledWith('repo-lantern', 'lantern-service');
    expect(within(screen.getByRole('rowgroup', { name: 'Unattached' })).queryByRole('button', { name: /^Prune/ })).toBeNull();
  });

  it.each([
    { why: 'the group is not a repository', over: { groupBy: 'state' as FamiliarGroupBy } },
    { why: 'no shown row is landed or orphaned', over: { rows: rows.slice(0, 5) } },
    { why: 'the landed worktree has a live session', over: { rows: [{ ...rows[5], session: rows[0].session }] } },
  ])('offers no Prune when $why', ({ over }) => {
    render(<FamiliarTable {...props(over)} />);
    expect(screen.queryByRole('button', { name: /^Prune/ })).toBeNull();
  });

  it('prunes by the repository name when two repositories share it', () => {
    const twins = props({ rows: [rows[6], { ...rows[5], repoName: 'lantern-service' }], unattached: [] });
    render(<FamiliarTable {...twins} />);
    const group = screen.getByRole('rowgroup', { name: 'lantern-service (repo-kite)' });
    fireEvent.click(within(group).getByRole('button', { name: PRUNE_LANTERN }));
    expect(twins.actions.onPrune).toHaveBeenCalledWith('repo-kite', 'lantern-service');
  });

  it('gives every row the same cells, in the fixed column order', () => {
    render(<FamiliarTable {...props({ groupBy: 'state' })} />);
    const headers = screen.getAllByRole('columnheader').map((cell) => cell.textContent);
    expect(headers).toEqual(['Status icon', 'Familiar', 'Repository', 'State', 'In state', 'PR', 'Actions']);
    const cells = screen.getAllByRole('row').map((row) => within(row).queryAllByRole('cell').length);
    expect(new Set(cells.filter((count) => count > 0))).toEqual(new Set([headers.length]));
  });
});

describe('familiarStatus', () => {
  const none = { rows: [], unattached: [], totalCount: 0 };

  it.each([
    { over: { ...none, loading: true }, want: FAMILIAR_TEXT.loading },
    { over: { ...none, available: false }, want: FAMILIAR_TEXT.unavailable },
    { over: none, want: FAMILIAR_TEXT.none },
    { over: { rows: [], unattached: [] }, want: FAMILIAR_TEXT.noMatch },
    { over: { loading: true }, want: undefined },
    { over: { rows: [], unattached }, want: undefined },
  ])('says $want', ({ over, want }) => {
    expect(familiarStatus(props(over))).toBe(want);
  });
});
