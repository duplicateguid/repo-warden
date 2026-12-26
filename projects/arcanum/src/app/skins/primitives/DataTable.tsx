import type { ReactNode } from 'react';
import { cn } from '@loom/utils';

export interface DataColumn<Row> {
  id: string;
  header: ReactNode;
  cell: (row: Row) => ReactNode;
  /** Right-aligns the header and cells. */
  numeric?: boolean;
  /** Takes the width the other columns leave; a skin may truncate it. */
  grow?: boolean;
  /** Tooltip for a cell. Defaults to the cell's own text when it is plain text. */
  title?: (row: Row) => string | undefined;
}

export interface DataTableProps<Row> {
  /** To hide a column, leave it out. */
  columns: ReadonlyArray<DataColumn<Row>>;
  rows: ReadonlyArray<Row>;
  rowKey: (row: Row) => string | number;
  /** Accessible name of the table. */
  label?: string;
  /** Shown instead of the table when there are no rows. */
  empty?: ReactNode;
  isSelected?: (row: Row) => boolean;
  className?: string;
}

function plainText(content: ReactNode): string | undefined {
  return typeof content === 'string' || typeof content === 'number' ? String(content) : undefined;
}

function DataCell<Row>({ column, row }: Readonly<{ column: DataColumn<Row>; row: Row }>) {
  const content = column.cell(row);
  return (
    <td
      className="arc-table-cell"
      data-numeric={column.numeric || undefined}
      data-grow={column.grow || undefined}
      title={column.title ? column.title(row) : plainText(content)}
    >
      {content}
    </td>
  );
}

type RowProps<Row> = Pick<DataTableProps<Row>, 'columns' | 'rowKey' | 'isSelected'> & { rows: ReadonlyArray<Row> };

function DataHead<Row>({ columns }: Readonly<{ columns: ReadonlyArray<DataColumn<Row>> }>) {
  return (
    <thead>
      <tr>
        {columns.map((column) => (
          <th key={column.id} scope="col" className="arc-table-head-cell" data-numeric={column.numeric || undefined}>
            {column.header}
          </th>
        ))}
      </tr>
    </thead>
  );
}

function DataRows<Row>({ columns, rows, rowKey, isSelected }: Readonly<RowProps<Row>>) {
  return (
    <>
      {rows.map((row) => (
        <tr key={rowKey(row)} className="arc-table-row" data-selected={isSelected?.(row) || undefined}>
          {columns.map((column) => (
            <DataCell key={column.id} column={column} row={row} />
          ))}
        </tr>
      ))}
    </>
  );
}

/** A table whose look comes from the active skin's `.arc-table*` rules. */
export function DataTable<Row>({ columns, rows, rowKey, label, empty, isSelected, className }: Readonly<DataTableProps<Row>>) {
  if (rows.length === 0 && empty !== undefined) return <div className="arc-table-empty">{empty}</div>;
  return (
    <div className={cn('arc-table-wrap', className)}>
      <table className="arc-table" aria-label={label}>
        <DataHead columns={columns} />
        <tbody>
          <DataRows columns={columns} rows={rows} rowKey={rowKey} isSelected={isSelected} />
        </tbody>
      </table>
    </div>
  );
}

export interface DataGroup<Row> {
  name: string;
  rows: ReadonlyArray<Row>;
}

export type GroupedDataTableProps<Row> = Omit<DataTableProps<Row>, 'rows'> & {
  groups: ReadonlyArray<DataGroup<Row>>;
};

/** A row spanning every column, for a group's heading or its empty note. */
function SpanRow({ span, className, header, children }: Readonly<{ span: number; className: string; header?: boolean; children: ReactNode }>) {
  const Cell = header ? 'th' : 'td';
  return (
    <tr>
      <Cell colSpan={span} scope={header ? 'rowgroup' : undefined} className={className}>
        {children}
      </Cell>
    </tr>
  );
}

/**
 * One table with a heading row per group, so the columns of all groups line up.
 * `empty` is shown under a group without rows, or alone when there are no groups.
 */
export function GroupedDataTable<Row>({ columns, groups, rowKey, label, empty, isSelected, className }: Readonly<GroupedDataTableProps<Row>>) {
  const span = columns.length;
  if (groups.length === 0 && empty !== undefined) return <div className="arc-table-empty">{empty}</div>;
  return (
    <div className={cn('arc-table-wrap', className)}>
      <table className="arc-table" aria-label={label}>
        <DataHead columns={columns} />
        {groups.map(({ name, rows }) => (
          <tbody key={name} aria-label={name}>
            <SpanRow span={span} header className="arc-table-group-cell border-b border-[var(--arc-border)] px-2 pt-4 pb-1 text-left text-sm font-semibold">
              {name} ({rows.length})
            </SpanRow>
            {rows.length === 0 && empty !== undefined && (
              <SpanRow span={span} className="arc-table-empty px-2 py-2">
                {empty}
              </SpanRow>
            )}
            <DataRows columns={columns} rows={rows} rowKey={rowKey} isSelected={isSelected} />
          </tbody>
        ))}
      </table>
    </div>
  );
}
