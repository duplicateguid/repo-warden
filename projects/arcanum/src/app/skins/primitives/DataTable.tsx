import type { HTMLAttributes, ReactNode } from 'react';
import { cn } from '@loom/utils';

export interface DataColumn<Row> {
  id: string;
  header: ReactNode;
  cell: (row: Row) => ReactNode;
  /** Right-aligns the header and cells. */
  numeric?: boolean;
  /** The column's width, for a table with a fixed layout. */
  width?: string;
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
  /**
   * What a row that is not made of columns holds: it spans them all. A row
   * that returns undefined is drawn by the columns.
   */
  fullRow?: (row: Row) => ReactNode;
  /** A row shown for context only, which the skin draws faded. */
  isDimmed?: (row: Row) => boolean;
  /** More attributes for a row, such as what makes it focusable and clickable. */
  rowProps?: (row: Row) => HTMLAttributes<HTMLTableRowElement> & { [data: `data-${string}`]: string | undefined };
  className?: string;
  /** A short line under the column headings, saying how the table is used. */
  hint?: string;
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

type RowProps<Row> = Pick<DataTableProps<Row>, 'columns' | 'rowKey' | 'fullRow' | 'isSelected' | 'isDimmed' | 'rowProps'> & {
  rows: ReadonlyArray<Row>;
};

function DataHead<Row>({ columns, hint }: Readonly<{ columns: ReadonlyArray<DataColumn<Row>>; hint?: string }>) {
  return (
    <thead>
      <tr>
        {columns.map((column) => (
          <th
            key={column.id}
            scope="col"
            className="arc-table-head-cell"
            data-numeric={column.numeric || undefined}
            style={column.width ? { width: column.width } : undefined}
          >
            {column.header}
          </th>
        ))}
      </tr>
      {hint && (
        <tr>
          <td colSpan={columns.length} className="arc-table-hint whitespace-normal px-2 pt-1 text-[11px] text-[var(--arc-text-muted)]">
            {hint}
          </td>
        </tr>
      )}
    </thead>
  );
}

function DataRow<Row>({ row, columns, fullRow, isSelected, isDimmed, rowProps }: Readonly<Omit<RowProps<Row>, 'rows' | 'rowKey'> & { row: Row }>) {
  const full = fullRow?.(row);
  return (
    <tr
      {...rowProps?.(row)}
      className="arc-table-row"
      data-selected={isSelected?.(row) || undefined}
      data-dimmed={isDimmed?.(row) || undefined}
    >
      {full === undefined ? (
        columns.map((column) => <DataCell key={column.id} column={column} row={row} />)
      ) : (
        <td className="arc-table-cell" colSpan={columns.length}>
          {full}
        </td>
      )}
    </tr>
  );
}

function DataRows<Row>({ rows, rowKey, ...row }: Readonly<RowProps<Row>>) {
  return (
    <>
      {rows.map((each) => (
        <DataRow key={rowKey(each)} row={each} {...row} />
      ))}
    </>
  );
}

/** A table whose look comes from the active skin's `.arc-table*` rules. */
export function DataTable<Row>({
  columns,
  rows,
  rowKey,
  label,
  empty,
  fullRow,
  isSelected,
  isDimmed,
  rowProps,
  className,
  hint,
}: Readonly<DataTableProps<Row>>) {
  if (rows.length === 0 && empty !== undefined) return <div className="arc-table-empty">{empty}</div>;
  return (
    <div className={cn('arc-table-wrap', className)}>
      <table className="arc-table" aria-label={label}>
        <DataHead columns={columns} hint={hint} />
        <tbody>
          <DataRows
            columns={columns}
            rows={rows}
            rowKey={rowKey}
            fullRow={fullRow}
            isSelected={isSelected}
            isDimmed={isDimmed}
            rowProps={rowProps}
          />
        </tbody>
      </table>
    </div>
  );
}

export interface DataGroup<Row> {
  name: string;
  rows: ReadonlyArray<Row>;
  /** Tooltip of the heading, saying what the group holds. */
  title?: string;
  /** What the heading says in brackets, instead of the number of rows. */
  countLabel?: string;
}

export type GroupedDataTableProps<Row, Group extends DataGroup<Row> = DataGroup<Row>> = Omit<DataTableProps<Row>, 'rows'> & {
  groups: ReadonlyArray<Group>;
  /**
   * A control for the whole group, at the right end of its heading. It is laid
   * over the heading, so a heading is the same height with or without one.
   */
  groupAction?: (group: Group) => ReactNode;
};

type SpanRowProps = Readonly<{ span: number; className: string; header?: boolean; title?: string; children: ReactNode }>;

/** A row spanning every column, for a group's heading or its empty note. */
function SpanRow({ span, className, header, title, children }: SpanRowProps) {
  const Cell = header ? 'th' : 'td';
  return (
    <tr>
      <Cell colSpan={span} scope={header ? 'rowgroup' : undefined} title={title} className={className}>
        {children}
      </Cell>
    </tr>
  );
}

/** The heading's text, with the group's control laid over its right end. */
function GroupHeading({ name, count, action }: Readonly<{ name: string; count: number | string; action: ReactNode }>) {
  const text = `${name} (${count})`;
  if (!action) return <>{text}</>;
  return (
    <span className="relative block">
      {text}
      <span className="arc-table-group-action absolute right-0 top-1/2 flex -translate-y-1/2 items-center">{action}</span>
    </span>
  );
}

/**
 * One table with a heading row per group, so the columns of all groups line up.
 * `empty` is shown under a group without rows, or alone when there are no groups.
 */
export function GroupedDataTable<Row, Group extends DataGroup<Row> = DataGroup<Row>>({
  columns,
  groups,
  rowKey,
  label,
  empty,
  isSelected,
  isDimmed,
  rowProps,
  className,
  groupAction,
  hint,
}: Readonly<GroupedDataTableProps<Row, Group>>) {
  const span = columns.length;
  if (groups.length === 0 && empty !== undefined) return <div className="arc-table-empty">{empty}</div>;
  return (
    <div className={cn('arc-table-wrap', className)}>
      <table className="arc-table" aria-label={label}>
        <DataHead columns={columns} hint={hint} />
        {groups.map((group) => (
          <tbody key={group.name} aria-label={group.name}>
            <SpanRow
              span={span}
              header
              title={group.title}
              className="arc-table-group-cell border-b border-[var(--arc-border)] px-2 pt-4 pb-1 text-left text-sm font-semibold"
            >
              <GroupHeading name={group.name} count={group.countLabel ?? group.rows.length} action={groupAction?.(group)} />
            </SpanRow>
            {group.rows.length === 0 && empty !== undefined && (
              <SpanRow span={span} className="arc-table-empty px-2 py-2">
                {empty}
              </SpanRow>
            )}
            <DataRows
              columns={columns}
              rows={group.rows}
              rowKey={rowKey}
              isSelected={isSelected}
              isDimmed={isDimmed}
              rowProps={rowProps}
            />
          </tbody>
        ))}
      </table>
    </div>
  );
}
