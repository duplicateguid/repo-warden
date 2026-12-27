/**
 * What makes the Familiars table's rows selectable: one row in the tab order,
 * a click or an arrow key to move the selection, a double click or Enter to
 * open. A control inside a row keeps its own clicks and keys.
 *
 * Ctrl or Cmd with a click, or Space, marks a row or takes its mark; Shift with
 * a click marks the range from the selected row; Escape (the view's) ends it.
 * While rows are marked the arrow keys move without changing anything.
 */
import { useCallback, useRef, type KeyboardEvent, type MouseEvent } from 'react';
import type { Familiar } from '../../api/client';
import type { DataTableProps } from '../../skins/primitives/DataTable';
import type { FamiliarListProps } from '../../views/useFamiliars';

const ROW_ATTRIBUTE = 'data-familiar-row';
const CONTROLS = 'a,button,input,label';
const STEPS: Record<string, number> = { ArrowUp: -1, ArrowDown: 1 };

type Props = Readonly<
  Pick<FamiliarListProps, 'allRows' | 'selectedId' | 'markedIds' | 'onSelect' | 'onToggleMark' | 'onMarkRange' | 'actions'>
>;
type RowAttributes = ReturnType<NonNullable<DataTableProps<Familiar>['rowProps']>>;

const inControl = (target: EventTarget) => target instanceof Element && target.closest(CONTROLS) !== null;

const tableRows = (scope: ParentNode | null | undefined) =>
  Array.from(scope?.querySelectorAll<HTMLElement>(`[${ROW_ATTRIBUTE}]`) ?? []);

export function useRowSelection(props: Props, keyOf: (row: Familiar) => string) {
  const { allRows, selectedId, markedIds, onSelect, onToggleMark, onMarkRange, actions } = props;
  const container = useRef<HTMLDivElement>(null);
  const byKey = new Map(allRows.map((row) => [keyOf(row), row]));

  /** Selects the row with a key and moves to it. */
  const show = useCallback(
    (row: Familiar) => {
      onSelect(row);
      tableRows(container.current)
        .find((element) => element.getAttribute(ROW_ATTRIBUTE) === keyOf(row))
        ?.focus();
    },
    [keyOf, onSelect],
  );

  const move = (from: HTMLElement, step: number) => {
    const elements = tableRows(container.current);
    const next = elements[elements.indexOf(from) + step];
    const row = byKey.get(next?.getAttribute(ROW_ATTRIBUTE) ?? '');
    if (!row) return;
    if (!markedIds) onSelect(row);
    next.focus();
  };

  /** The rows on screen from the selected one to `row`, both included. */
  const rangeTo = (row: Familiar): Familiar[] => {
    const shown = tableRows(container.current).map((element) => byKey.get(element.getAttribute(ROW_ATTRIBUTE) ?? ''));
    const to = shown.findIndex((each) => each === row);
    const from = shown.findIndex((each) => each?.id === selectedId);
    const start = from < 0 ? to : from;
    return shown.slice(Math.min(start, to), Math.max(start, to) + 1).filter((each) => each !== undefined);
  };

  const onKeyDown = (row: Familiar) => (event: KeyboardEvent<HTMLTableRowElement>) => {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const step = STEPS[event.key];
    if (step) {
      event.preventDefault();
      move(event.currentTarget, step);
    } else if (event.target === event.currentTarget && (event.key === 'Enter' || event.key === ' ')) {
      event.preventDefault();
      if (event.key === 'Enter') actions.onOpen(row);
      else onToggleMark(row);
    }
  };

  const modified = (event: MouseEvent) => event.ctrlKey || event.metaKey || event.shiftKey;

  const onClick = (row: Familiar) => (event: MouseEvent) => {
    if (inControl(event.target)) return;
    if (event.shiftKey) onMarkRange(rangeTo(row));
    else if (event.ctrlKey || event.metaKey) onToggleMark(row);
    else onSelect(row);
  };

  const isSelected = (row: Familiar) => (markedIds ? markedIds.has(row.id) : row.id === selectedId);

  const rowProps = (row: Familiar): RowAttributes => ({
    [ROW_ATTRIBUTE]: keyOf(row),
    tabIndex: row.id === selectedId ? 0 : -1,
    'aria-selected': isSelected(row),
    // Shift-click would otherwise select the text between the two rows.
    onMouseDown: (event: MouseEvent) => {
      if (event.shiftKey) event.preventDefault();
    },
    onClick: onClick(row),
    onDoubleClick: (event: MouseEvent) => {
      if (!inControl(event.target) && !modified(event)) actions.onOpen(row);
    },
    onKeyDown: onKeyDown(row),
  });

  return { container, show, isSelected, rowProps };
}
