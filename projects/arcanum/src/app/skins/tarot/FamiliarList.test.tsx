import { fireEvent, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { FAMILIAR_TEXT } from '../../components/familiar/FamiliarTable';
import { UNATTACHED_GROUP, UNATTACHED_HINT } from '../../components/familiar/familiarRows';
import type { FamiliarListProps } from '../../views/useFamiliars';
import { FIXTURE_FAMILIARS } from '../fixtureFamiliars';
import { OpenSurfaces } from '../primitives/Surface';
import { renderUnderSkin } from '../primitives/skinFixture';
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

/** As the shell draws a destination: on the open page. */
const show = (over: Partial<FamiliarListProps> = {}) =>
  renderUnderSkin('tarot', <OpenSurfaces><FamiliarList {...props(over)} /></OpenSurfaces>);

const empty = { rows: [], unattached: [], totalCount: 0 };

describe('Tarot FamiliarList', () => {
  it('draws one open table with a group per state and the unattached group last', () => {
    show();
    const tables = screen.getAllByRole('table');
    expect(tables).toHaveLength(1);
    const region = screen.getByRole('region', { name: FAMILIAR_TEXT.table });
    // Open page: no paper ground and no printed frame around the table.
    expect(region).toHaveClass('arc-block');
    expect(region).not.toHaveClass('arc-surface');
    expect(screen.queryByTestId('surface-frame')).toBeNull();

    const groups = within(tables[0]).getAllByRole('rowgroup').slice(1);
    expect(groups).toHaveLength(8);
    expect(groups.at(-1)).toHaveAccessibleName(UNATTACHED_GROUP);
    const heading = within(tables[0]).getByRole('rowheader', { name: `${UNATTACHED_GROUP} (1)` });
    expect(heading).toHaveClass('arc-table-group-cell');
    expect(heading).toHaveAttribute('title', UNATTACHED_HINT);
  });

  it('names each state beside its glyph and offers the row actions', () => {
    const all = props();
    renderUnderSkin('tarot', <FamiliarList {...all} />);
    const row = screen.getByRole('row', { name: /Choose a default theme/ });
    expect(within(row).getByRole('img', { name: 'Needs you' })).toBeInTheDocument();
    expect(within(row).getByText('Needs you')).toBeInTheDocument();

    expect(within(row).getByRole('link', { name: 'Open: Choose a default theme' })).toHaveAttribute('title', 'Open in the Claude app');
    fireEvent.click(screen.getByRole('button', { name: `Open: ${rows[1].session!.name}` }));
    expect(all.actions.onOpenSession).toHaveBeenCalledWith(rows[1]);
    fireEvent.click(within(row).getByRole('button', { name: 'Open terminal: Choose a default theme' }));
    expect(all.actions.onOpenTerminal).toHaveBeenCalledWith(rows[0]);
    fireEvent.click(screen.getByRole('button', { name: 'Remove: fix/retries' }));
    expect(all.actions.onRemove).toHaveBeenCalledWith(rows[4]);

    const loose = screen.getByRole('row', { name: /Sketch a logo/ });
    expect(within(loose).getAllByRole('button').map((button) => button.textContent)).toEqual(['Open']);
  });

  it.each([
    { over: { ...empty, loading: true }, text: FAMILIAR_TEXT.loading },
    { over: { ...empty, available: false }, text: FAMILIAR_TEXT.unavailable },
    { over: empty, text: FAMILIAR_TEXT.none },
    { over: { rows: [], unattached: [] }, text: FAMILIAR_TEXT.noMatch },
  ])('says $text instead of the table', ({ over, text }) => {
    show(over);
    expect(screen.getByText(text)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it.each([
    { kind: 'a first load', over: empty, table: false },
    { kind: 'a refresh', over: {}, table: true },
  ])('offers a retry after $kind fails', ({ over, table }) => {
    const onRetry = vi.fn();
    show({ ...over, error: 'boom', onRetry });
    expect(screen.getByRole('alert')).toHaveTextContent('boom');
    fireEvent.click(screen.getByRole('button', { name: FAMILIAR_TEXT.retry }));
    expect(onRetry).toHaveBeenCalled();
    expect(screen.queryByRole('table') !== null).toBe(table);
  });
});
