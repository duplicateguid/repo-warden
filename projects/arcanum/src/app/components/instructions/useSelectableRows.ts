/**
 * What makes a table's rows selectable: one row in the tab order, a click, Enter
 * or Space to select, and the arrow keys to move the selection. A control inside
 * a row keeps its own clicks and keys.
 */
import type { KeyboardEvent, MouseEvent } from 'react';

const ROW_ATTRIBUTE = 'data-instruction-row';
const CONTROLS = 'a,button';
const STEPS: Record<string, number> = { ArrowUp: -1, ArrowDown: 1 };

const inControl = (target: EventTarget) => target instanceof Element && target.closest(CONTROLS) !== null;

export function useSelectableRows(ids: ReadonlyArray<string>, selected: string | null, onSelect: (id: string) => void) {
  const tabStop = selected !== null && ids.includes(selected) ? selected : ids[0];

  const move = (from: HTMLElement, step: number) => {
    const rows = Array.from(from.closest('table')?.querySelectorAll<HTMLElement>(`[${ROW_ATTRIBUTE}]`) ?? []);
    const next = rows[rows.indexOf(from) + step];
    if (!next) return;
    onSelect(next.getAttribute(ROW_ATTRIBUTE) as string);
    next.focus();
  };

  const onKeyDown = (id: string) => (event: KeyboardEvent<HTMLTableRowElement>) => {
    if (event.altKey || event.ctrlKey || event.metaKey || inControl(event.target)) return;
    const step = STEPS[event.key];
    if (step) {
      event.preventDefault();
      move(event.currentTarget, step);
    } else if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      onSelect(id);
    }
  };

  return (id: string) => ({
    [ROW_ATTRIBUTE]: id,
    tabIndex: id === tabStop ? 0 : -1,
    'aria-selected': id === selected,
    onClick: (event: MouseEvent) => {
      if (!inControl(event.target)) onSelect(id);
    },
    onKeyDown: onKeyDown(id),
  });
}
