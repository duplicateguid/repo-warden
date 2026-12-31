/**
 * Which familiar's details are shown, and which lineage rows are closed.
 * Exactly one visible row is selected: the one chosen, by a click, a key or the
 * `row` parameter, and while there is none such the most urgent one the filters
 * let through, not one shown only as the ancestor of another.
 *
 * Rows can also be marked, to remove their worktrees together. Only a row whose
 * worktree can be removed takes a mark, and loses it when that changes, for
 * instance when a session moves in. Marks are not written to the address.
 */
import { useMemo, useState } from 'react';
import type { Familiar } from '../../api/client';
import { mostUrgentRow, type FamiliarGroupBy } from '../../components/familiar/familiarRows';
import { removeBlocker } from '../../components/familiar/FamiliarDetails';
import { familiarKeys, isUnder, linkParents, visibleInLineage } from '../../components/familiar/lineage';

interface SelectionInput {
  /** Every row, whatever the filters show. */
  allRows: ReadonlyArray<Familiar>;
  /** The rows the filters let through. */
  matching: ReadonlyArray<Familiar>;
  group: FamiliarGroupBy;
  /** The `row` parameter. */
  urlRow: string | null;
  writeRow: (id: string) => void;
}

interface ChoiceInput extends Pick<SelectionInput, 'urlRow' | 'writeRow'> {
  /** The rows that can be chosen. */
  visible: ReadonlyArray<Familiar>;
  /** Those the default is taken from. */
  defaults: ReadonlyArray<Familiar>;
  /** The one marked row, which is then the selected one. */
  sole?: string;
}

/** The selected row: what was chosen last, until the address names another. */
function useChosenRow({ visible, defaults, urlRow, writeRow, sole }: ChoiceInput) {
  const [held, setHeld] = useState({ url: urlRow, id: urlRow });
  const id = sole ?? (held.url === urlRow ? held.id : urlRow);
  const selected = visible.find((row) => row.id === id) ?? mostUrgentRow(defaults);
  // Held, so that the selection stays when another row becomes more urgent.
  const next = selected?.id ?? id;
  if (held.url !== urlRow || held.id !== next) setHeld({ url: urlRow, id: next });
  /** Selects without writing the address. */
  const hold = (row: Familiar) => setHeld({ url: urlRow, id: row.id });
  const select = (row: Familiar) => {
    hold(row);
    writeRow(row.id);
  };
  return { selected, select, hold };
}

const sameOrNone = (ids: ReadonlySet<string>) => (ids.size > 0 ? ids : undefined);

/** The marked rows that still can be; gone for good once one cannot, or the address names another row. */
function useMarks(visible: ReadonlyArray<Familiar>, urlRow: string | null) {
  const [marks, setMarks] = useState<{ url: string | null; ids: ReadonlySet<string> }>();
  const allowed = new Set(visible.filter((row) => !removeBlocker(row)).map((row) => row.id));
  const current = marks?.url === urlRow ? marks.ids : undefined;
  const ids = current && sameOrNone(new Set([...current].filter((id) => allowed.has(id))));
  const mark = (next: ReadonlySet<string> | undefined) => setMarks(next && sameOrNone(next) && { url: urlRow, ids: next });
  if (marks && ids?.size !== marks.ids.size) mark(ids);
  return { ids, allowed, mark };
}

const flipped = (set: ReadonlySet<string>, key: string) => {
  const next = new Set(set);
  if (!next.delete(key)) next.add(key);
  return next;
};

export function useFamiliarSelection({ allRows, matching, group, urlRow, writeRow }: SelectionInput) {
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set<string>());
  const { keys, links } = useMemo(() => ({ keys: familiarKeys(allRows), links: linkParents(allRows) }), [allRows]);
  const matched = new Set(matching);
  const visible = group === 'lineage' ? visibleInLineage(allRows, matched, collapsed) : matching;
  const shownMatches = visible.filter((row) => matched.has(row));
  // A collapse can hide every match and leave only the rows over them.
  const defaults = shownMatches.length > 0 ? shownMatches : visible;
  const marks = useMarks(visible, urlRow);
  const sole = marks.ids?.size === 1 ? [...marks.ids][0] : undefined;
  const { selected, select: choose, hold } = useChosenRow({ visible, defaults, urlRow, writeRow, sole });

  const select = (row: Familiar) => {
    marks.mark(undefined);
    choose(row);
  };

  const toggleMark = (row: Familiar) => {
    if (!marks.allowed.has(row.id)) return;
    // The first mark on the selected row keeps it, so that the keys can go on from it.
    const starting = !marks.ids && row.id === selected?.id;
    const own = selected && marks.allowed.has(selected.id) ? [selected.id] : [];
    const base = marks.ids ?? new Set(own);
    marks.mark(starting ? new Set([row.id]) : flipped(base, row.id));
    hold(row);
  };

  const markRange = (rows: ReadonlyArray<Familiar>) => {
    const ids = new Set(rows.map((row) => row.id).filter((id) => marks.allowed.has(id)));
    if (ids.size > 0) marks.mark(ids);
  };

  /** The rows marked together, when there are several. */
  const several = marks.ids && marks.ids.size > 1 ? visible.filter((row) => marks.ids?.has(row.id)) : undefined;

  const toggle = (row: Familiar) => {
    const key = keys.get(row) ?? row.id;
    // A collapse that would hide the selected row selects the row that closes over it.
    if (!collapsed.has(key) && selected && isUnder(links, selected, row)) select(row);
    setCollapsed(flipped(collapsed, key));
  };

  const parent = selected && links.get(selected);
  return {
    selected,
    select,
    markedIds: marks.ids,
    several,
    toggleMark,
    markRange,
    /** Leaves the marked rows as given; none ends marking. */
    mark: marks.mark,
    clearMarks: () => {
      if (selected) select(selected);
    },
    collapsed,
    toggle,
    /** The selected row's parent row, and whether it can be moved to. */
    parent,
    parentShown: Boolean(parent && visible.includes(parent)),
  };
}
