/**
 * Which familiar's details are shown, and which lineage rows are closed.
 * Exactly one visible row is selected: the one chosen, by a click, a key or the
 * `row` parameter, and while there is none such the most urgent one the filters
 * let through, not one shown only as the ancestor of another.
 */
import { useMemo, useState } from 'react';
import type { Familiar } from '../api/client';
import { mostUrgentRow, type FamiliarGroupBy } from '../components/familiar/familiarRows';
import { familiarKeys, isUnder, linkParents, visibleInLineage } from '../components/familiar/lineage';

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
}

/** The selected row: what was chosen last, until the address names another. */
function useChosenRow({ visible, defaults, urlRow, writeRow }: ChoiceInput) {
  const [held, setHeld] = useState({ url: urlRow, id: urlRow });
  const id = held.url === urlRow ? held.id : urlRow;
  const selected = visible.find((row) => row.id === id) ?? mostUrgentRow(defaults);
  // Held, so that the selection stays when another row becomes more urgent.
  const next = selected?.id ?? id;
  if (held.url !== urlRow || held.id !== next) setHeld({ url: urlRow, id: next });
  const select = (row: Familiar) => {
    setHeld({ url: urlRow, id: row.id });
    writeRow(row.id);
  };
  return { selected, select };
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
  const { selected, select } = useChosenRow({ visible, defaults, urlRow, writeRow });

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
    collapsed,
    toggle,
    /** The selected row's parent row, and whether it can be moved to. */
    parent,
    parentShown: Boolean(parent && visible.includes(parent)),
  };
}
