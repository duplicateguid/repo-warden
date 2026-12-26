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

/** A table whose look comes from the active skin's `.arc-table*` rules. */
export function DataTable<Row>({ columns, rows, rowKey, label, empty, isSelected, className }: Readonly<DataTableProps<Row>>) {
  if (rows.length === 0 && empty !== undefined) return <div className="arc-table-empty">{empty}</div>;
  return (
    <div className={cn('arc-table-wrap', className)}>
      <table className="arc-table" aria-label={label}>
        <thead>
          <tr>
            {columns.map((column) => (
              <th key={column.id} scope="col" className="arc-table-head-cell" data-numeric={column.numeric || undefined}>
                {column.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={rowKey(row)} className="arc-table-row" data-selected={isSelected?.(row) || undefined}>
              {columns.map((column) => (
                <DataCell key={column.id} column={column} row={row} />
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
