import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import type { FamiliarListProps } from '../../views/useFamiliars';
import { FAMILIAR_TEXT, FamiliarTable, familiarStatus } from './FamiliarTable';
import { listProps } from './listPropsFixture';
import type { FamiliarGroupBy } from './familiarRows';

const { rows, unattached } = FIXTURE_FAMILIARS;
const PRUNE_KITE = 'Prune: paper-kite';
const PRUNE_LANTERN = 'Prune: lantern-service';

const props = (over: Partial<FamiliarListProps> = {}) => listProps({ groupBy: 'repo', ...over });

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
    { why: 'the server says the prune keeps it', over: { rows: [{ ...rows[5], cleanup: { wouldRemove: false, keptReason: 'it is locked' } }] } },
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
    expect(headers).toEqual(['Status icon', 'Familiar', 'Repository', 'In state', 'PR']);
    const cells = screen.getAllByRole('row').filter((row) => !row.closest('thead')).map((row) => within(row).queryAllByRole('cell').length);
    expect(new Set(cells.filter((count) => count > 0))).toEqual(new Set([headers.length]));
  });

  it('adds Why between Repository and In state on a wide page', () => {
    render(<FamiliarTable {...props({ groupBy: 'state', wide: true })} />);
    const headers = screen.getAllByRole('columnheader').map((cell) => cell.textContent);
    expect(headers).toEqual(['Status icon', 'Familiar', 'Repository', 'Why', 'In state', 'PR']);
    expect(screen.getByRole('cell', { name: 'Waiting for permission to run a command' })).toHaveAttribute(
      'title',
      'Waiting for permission to run a command',
    );
  });
});

describe('selecting a row', () => {
  const all = [...rows, ...unattached];
  const rowOf = (name: string) => screen.getByRole('row', { name: new RegExp(name) });

  const show = (selectedId = rows[0].id) => {
    const given = props({ groupBy: 'state', selectedId });
    render(<FamiliarTable {...given} />);
    return given;
  };

  it('keeps only the selected row in the tab order', () => {
    show();
    const marked = all.map((row) => [row.id, document.querySelector(`[data-familiar-row^="${row.id}|"]`)!]);
    expect(marked.filter(([, element]) => (element as HTMLElement).tabIndex === 0).map(([id]) => id)).toEqual([rows[0].id]);
    expect(screen.getAllByRole('row', { selected: true })).toHaveLength(1);
  });

  it('selects on a click and opens on a double click, but not from a link in the row', () => {
    const given = show();
    fireEvent.click(rowOf('fix/retries'));
    expect(given.onSelect).toHaveBeenLastCalledWith(rows[4]);
    fireEvent.doubleClick(rowOf('fix/retries'));
    expect(given.actions.onOpen).toHaveBeenLastCalledWith(rows[4]);

    const link = screen.getByRole('link', { name: 'Pull request #12, open' });
    fireEvent.click(link);
    fireEvent.doubleClick(link);
    expect(given.onSelect).toHaveBeenCalledTimes(1);
    expect(given.actions.onOpen).toHaveBeenCalledTimes(1);
  });

  it.each([
    { key: 'ArrowDown', from: 'Choose a default theme', to: rows[1] },
    { key: 'ArrowUp', from: 'Add export endpoint', to: rows[0] },
  ])('moves with $key across groups', ({ key, from, to }) => {
    const given = show();
    fireEvent.keyDown(rowOf(from), { key });
    expect(given.onSelect).toHaveBeenCalledWith(to);
    expect(document.activeElement).toBe(rowOf(to.session!.name));
  });

  it.each([
    { what: 'past the first row', key: 'ArrowUp', modifiers: {} },
    { what: 'with a modifier held', key: 'ArrowDown', modifiers: { ctrlKey: true } },
    { what: 'for another key', key: 'a', modifiers: {} },
  ])('stays $what', ({ key, modifiers }) => {
    const given = show();
    fireEvent.keyDown(rowOf('Choose a default theme'), { key, ...modifiers });
    expect(given.onSelect).not.toHaveBeenCalled();
  });

  it('opens the row on Enter, unless the key is a control inside it', () => {
    const given = show();
    fireEvent.keyDown(screen.getByRole('link', { name: 'Pull request #12, open' }), { key: 'Enter' });
    expect(given.actions.onOpen).not.toHaveBeenCalled();
    fireEvent.keyDown(rowOf('Choose a default theme'), { key: 'Enter' });
    expect(given.actions.onOpen).toHaveBeenCalledWith(rows[0]);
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
