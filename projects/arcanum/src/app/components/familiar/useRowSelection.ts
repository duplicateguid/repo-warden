/**
 * What makes the Familiars table's rows selectable: one row in the tab order,
 * a click or an arrow key to move the selection, a double click or Enter to
 * open. A control inside a row keeps its own clicks and keys.
 */
import { useCallback, useRef, type KeyboardEvent, type MouseEvent } from 'react';
import type { Familiar } from '../../api/client';
import type { DataTableProps } from '../../skins/primitives/DataTable';
import type { FamiliarListProps } from '../../views/useFamiliars';

const ROW_ATTRIBUTE = 'data-familiar-row';
const CONTROLS = 'a,button,input,label';
const STEPS: Record<string, number> = { ArrowUp: -1, ArrowDown: 1 };

type Props = Readonly<Pick<FamiliarListProps, 'allRows' | 'selectedId' | 'onSelect' | 'actions'>>;
type RowAttributes = ReturnType<NonNullable<DataTableProps<Familiar>['rowProps']>>;

const inControl = (target: EventTarget) => target instanceof Element && target.closest(CONTROLS) !== null;

const tableRows = (scope: ParentNode | null | undefined) =>
  Array.from(scope?.querySelectorAll<HTMLElement>(`[${ROW_ATTRIBUTE}]`) ?? []);

export function useRowSelection({ allRows, selectedId, onSelect, actions }: Props, keyOf: (row: Familiar) => string) {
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
    onSelect(row);
    next.focus();
  };

  const onKeyDown = (row: Familiar) => (event: KeyboardEvent<HTMLTableRowElement>) => {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const step = STEPS[event.key];
    if (step) {
      event.preventDefault();
      move(event.currentTarget, step);
    } else if (event.key === 'Enter' && event.target === event.currentTarget) {
      event.preventDefault();
      actions.onOpen(row);
    }
  };

  const isSelected = (row: Familiar) => row.id === selectedId;

  const rowProps = (row: Familiar): RowAttributes => ({
    [ROW_ATTRIBUTE]: keyOf(row),
    tabIndex: isSelected(row) ? 0 : -1,
    'aria-selected': isSelected(row),
    onClick: (event: MouseEvent) => {
      if (!inControl(event.target)) onSelect(row);
    },
    onDoubleClick: (event: MouseEvent) => {
      if (!inControl(event.target)) actions.onOpen(row);
    },
    onKeyDown: onKeyDown(row),
  });

  return { container, show, isSelected, rowProps };
}
