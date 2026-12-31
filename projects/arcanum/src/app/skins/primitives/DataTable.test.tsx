import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { DataTable, GroupedDataTable, type DataColumn } from './DataTable';

interface Row {
  id: number;
  name: string;
  count: number;
}

const LONG_NAME = 'a very long pull request title that cannot fit on one line';
const ROWS: Row[] = [
  { id: 1, name: LONG_NAME, count: 3 },
  { id: 2, name: 'second', count: 0 },
];
const LABEL = 'Things';
const EMPTY = 'Nothing yet.';

const COLUMNS: DataColumn<Row>[] = [
  { id: 'name', header: 'Name', cell: (row) => row.name, grow: true },
  { id: 'count', header: 'Count', cell: (row) => row.count, numeric: true },
  { id: 'badge', header: 'Badge', cell: (row) => <b>{row.id}</b> },
  { id: 'tip', header: 'Tip', cell: () => <i>x</i>, title: (row) => `row ${row.id}` },
];

function renderTable(props: Partial<Parameters<typeof DataTable<Row>>[0]> = {}) {
  return render(<DataTable columns={COLUMNS} rows={ROWS} rowKey={(row) => row.id} label={LABEL} {...props} />);
}

describe('DataTable', () => {
  it('gives a column the width it asks for', () => {
    renderTable({ columns: [{ ...COLUMNS[0], width: '40%' }, COLUMNS[1]] });
    const [name, count] = screen.getAllByRole('columnheader');
    expect(name.style.width).toBe('40%');
    expect(count.getAttribute('style')).toBeNull();
  });

  it('renders the semantic classes, headers and one row per item', () => {
    renderTable({ className: 'mt-1' });
    const table = screen.getByRole('table', { name: LABEL });
    expect(table).toHaveClass('arc-table');
    expect(table.parentElement).toHaveClass('arc-table-wrap', 'mt-1');
    expect(screen.getAllByRole('columnheader').map((h) => h.textContent)).toEqual(['Name', 'Count', 'Badge', 'Tip']);
    expect(screen.getByRole('columnheader', { name: 'Count' })).toHaveClass('arc-table-head-cell');
    expect(screen.getAllByRole('row')).toHaveLength(ROWS.length + 1);
  });

  it.each([
    ['plain text takes its own text as the tooltip', 0, LONG_NAME],
    ['a number takes its own text as the tooltip', 1, '3'],
    ['an element has no tooltip', 2, null],
    ['a column can name its own tooltip', 3, 'row 1'],
  ])('%s', (_name, index, title) => {
    renderTable();
    expect(screen.getAllByRole('cell')[index].getAttribute('title')).toBe(title);
  });

  it('marks the growing and numeric columns', () => {
    renderTable();
    const [name, count] = screen.getAllByRole('cell');
    expect(name).toHaveAttribute('data-grow');
    expect(name).not.toHaveAttribute('data-numeric');
    expect(count).toHaveAttribute('data-numeric');
    expect(screen.getByRole('columnheader', { name: 'Count' })).toHaveAttribute('data-numeric');
  });

  it('marks only the selected rows', () => {
    renderTable({ isSelected: (row) => row.id === 2 });
    const [, first, second] = screen.getAllByRole('row');
    expect(first).not.toHaveAttribute('data-selected');
    expect(second).toHaveAttribute('data-selected');
  });

  it('shows the empty content instead of the table', () => {
    renderTable({ rows: [], empty: EMPTY });
    expect(screen.getByText(EMPTY)).toHaveClass('arc-table-empty');
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('keeps the headers for an empty table without empty content', () => {
    renderTable({ rows: [] });
    expect(screen.getAllByRole('row')).toHaveLength(1);
  });
});

describe('GroupedDataTable', () => {
  const renderGroups = (groups: { name: string; rows: Row[] }[], empty?: string) =>
    render(<GroupedDataTable columns={COLUMNS} groups={groups} rowKey={(row) => row.id} label={LABEL} empty={empty} />);

  it('heads each group in one table and notes an empty one', () => {
    renderGroups([{ name: 'Full', rows: ROWS }, { name: 'Bare', rows: [] }], EMPTY);

    expect(screen.getAllByRole('table')).toHaveLength(1);
    expect(screen.getByRole('rowheader', { name: 'Full (2)' })).toHaveAttribute('colspan', String(COLUMNS.length));
    expect(screen.getByRole('rowheader', { name: 'Bare (0)' })).toBeInTheDocument();
    expect(screen.getByRole('rowgroup', { name: 'Bare' })).toHaveTextContent(EMPTY);
  });

  it('shows only the empty note when there are no groups', () => {
    renderGroups([], EMPTY);

    expect(screen.getByText(EMPTY)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('keeps the headings without an empty note', () => {
    renderGroups([{ name: 'Bare', rows: [] }]);

    expect(screen.getByRole('rowgroup', { name: 'Bare' })).toHaveTextContent('Bare (0)');
  });

  it('lays a group\'s control over its heading and names what the group holds', () => {
    interface Tagged {
      name: string;
      rows: Row[];
      title?: string;
      tag?: string;
    }
    const groups: Tagged[] = [
      { name: 'Tagged', rows: ROWS, tag: 'Sweep', title: 'Rows with a tag' },
      { name: 'Plain', rows: ROWS },
    ];
    render(
      <GroupedDataTable
        columns={COLUMNS}
        groups={groups}
        rowKey={(row) => row.id}
        groupAction={(group: Tagged) => group.tag && <button type="button">{group.tag}</button>}
      />,
    );

    const tagged = screen.getByRole('rowheader', { name: /^Tagged \(2\)/ });
    expect(tagged).toHaveAttribute('title', 'Rows with a tag');
    expect(screen.getByRole('button', { name: 'Sweep' }).parentElement).toHaveClass('arc-table-group-action', 'absolute');
    const plain = screen.getByRole('rowheader', { name: 'Plain (2)' });
    expect(plain).not.toHaveAttribute('title');
    expect(plain.querySelector('.arc-table-group-action')).toBeNull();
  });
});

describe('DataTable fullRow', () => {
  it('spans a row it is given content for, and draws the others by column', () => {
    render(
      <DataTable
        columns={[
          { id: 'a', header: 'A', cell: (row: string) => `${row} a` },
          { id: 'b', header: 'B', cell: (row: string) => `${row} b` },
        ]}
        rows={['one', 'all']}
        rowKey={(row) => row}
        fullRow={(row) => (row === 'all' ? 'spanning' : undefined)}
      />,
    );
    expect(screen.getByRole('cell', { name: 'one b' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'spanning' })).toHaveAttribute('colspan', '2');
    expect(screen.queryByText('all a')).not.toBeInTheDocument();
  });
});
