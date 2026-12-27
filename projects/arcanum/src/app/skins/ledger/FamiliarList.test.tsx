import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { UNATTACHED_HINT } from '../../components/familiar/familiarRows';
import type { FamiliarListProps } from '../../views/useFamiliars';
import { FIXTURE_FAMILIARS } from '../fixtureFamiliars';
import { FamiliarList } from './FamiliarList';

const { rows, unattached } = FIXTURE_FAMILIARS;

function props(over: Partial<FamiliarListProps> = {}): FamiliarListProps {
  return {
    rows,
    unattached,
    allRows: [...rows, ...unattached],
    groupBy: 'state',
    totalCount: rows.length + unattached.length,
    available: true,
    loading: false,
    error: '',
    onRetry: vi.fn(),
    actions: { onOpenTerminal: vi.fn(), onOpenSession: vi.fn(), onRemove: vi.fn(), onPrune: vi.fn() },
    ...over,
  };
}

const empty = { rows: [], unattached: [], totalCount: 0 };

describe('Ledger FamiliarList', () => {
  it('draws one table with a group per state and the unattached group last', () => {
    render(<FamiliarList {...props()} />);
    const table = screen.getByRole('table', { name: 'Familiars' });
    const groups = within(table).getAllByRole('rowgroup').slice(1);
    expect(groups).toHaveLength(8);
    expect(groups.at(-1)).toHaveAccessibleName('Unattached');
    expect(within(table).getByRole('rowheader', { name: 'Unattached (1)' })).toHaveAttribute('title', UNATTACHED_HINT);
    expect(within(table).getByRole('link', { name: 'Pull request #12, open' })).toBeInTheDocument();
  });

  it.each([
    { over: { ...empty, loading: true }, text: 'Loading familiars…' },
    { over: { ...empty, available: false }, text: 'No agent session registry was found on this machine.' },
    { over: empty, text: 'No agent sessions or worktrees' },
    { over: { rows: [], unattached: [] }, text: 'Nothing matches the filters' },
  ])('says $text instead of the table', ({ over, text }) => {
    render(<FamiliarList {...props(over)} />);
    expect(screen.getByText(text)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it.each([
    { kind: 'a first load', over: empty, table: false },
    { kind: 'a refresh', over: {}, table: true },
  ])('offers a retry after $kind fails', ({ over, table }) => {
    const onRetry = vi.fn();
    render(<FamiliarList {...props({ ...over, error: 'boom', onRetry })} />);
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(onRetry).toHaveBeenCalled();
    expect(screen.queryByRole('table') !== null).toBe(table);
  });
});
