/**
 * The Familiars table and the words that stand in for it, shared by every
 * skin's presenter: one table on the shared worktree columns, grouped by state,
 * repository, origin or lineage. A skin only chooses what surrounds it.
 */
import { useCallback, useMemo, useRef, useState } from 'react';
import type { Familiar } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { DataTable, GroupedDataTable, type DataGroup } from '../../skins/primitives/DataTable';
import type { FamiliarActions } from '../../views/useFamiliarActions';
import type { FamiliarListProps } from '../../views/useFamiliars';
import type { NameNote } from './columns';
import { familiarColumns, type NameParts } from './familiarColumns';
import {
  familiarGroups,
  familiarLocation,
  familiarName,
  isPrunable,
  type BucketGroupBy,
  type FamiliarGroup,
} from './familiarRows';
import { buildLineage, familiarKeys, linkParents, subagentId, type TreeRow } from './lineage';
import { LINEAGE_TEXT, ParentNote, TreeLead, TreeTrail } from './LineageCells';

type Props = Readonly<FamiliarListProps>;

export const FAMILIAR_TEXT = {
  table: 'Familiars',
  loading: 'Loading familiars…',
  retry: 'Retry',
  unavailable: 'No agent session registry was found on this machine.',
  none: 'No agent sessions or worktrees',
  noMatch: 'Nothing matches the filters',
  prune: 'Prune',
  trees: 'Started by a session',
  noParent: 'No known parent',
} as const;

const TABLE_CLASS = '[&_table]:min-w-[56rem]';

/** What to say instead of the table, or nothing when there are rows to show. */
export function familiarStatus({ rows, unattached, totalCount, available, loading }: Props): string | undefined {
  if (loading && totalCount === 0) return FAMILIAR_TEXT.loading;
  if (!available) return FAMILIAR_TEXT.unavailable;
  if (totalCount === 0) return FAMILIAR_TEXT.none;
  return rows.length + unattached.length === 0 ? FAMILIAR_TEXT.noMatch : undefined;
}

/** Prune for one repository's group, offered only while it shows something to prune. */
function PruneGroup({ group, actions }: Readonly<{ group: FamiliarGroup; actions: FamiliarActions }>) {
  const { repoId, repoName = group.name } = group;
  const stale = group.rows.filter(isPrunable).length;
  if (!repoId || stale === 0) return null;
  return (
    <button
      type="button"
      onClick={() => actions.onPrune(repoId, repoName)}
      aria-label={`${FAMILIAR_TEXT.prune}: ${repoName}`}
      title={`Remove the landed and orphaned worktrees of ${repoName}`}
      className={accentAction('orange', 'sm')}
    >
      {FAMILIAR_TEXT.prune} ({stale})
    </button>
  );
}

/** Moves to the row with a key and marks it, for the links to a parent's row. */
function useRowFocus() {
  const container = useRef<HTMLDivElement>(null);
  const [focused, setFocused] = useState<string>();
  const show = useCallback((key: string) => {
    setFocused(key);
    const cells = container.current?.querySelectorAll<HTMLElement>('[data-familiar-row]') ?? [];
    Array.from(cells)
      .find((cell) => cell.dataset.familiarRow === key)
      ?.focus();
  }, []);
  return { container, focused, show };
}

/** What every grouping reads about who started whom. */
function useParents({ rows, unattached, allRows }: Props) {
  const { keys, links } = useMemo(() => ({ keys: familiarKeys(allRows), links: linkParents(allRows) }), [allRows]);
  const matching = useMemo(() => new Set([...rows, ...unattached]), [rows, unattached]);
  const keyOf = useCallback((row: Familiar) => keys.get(row) ?? row.id, [keys]);
  return { keys, links, matching, keyOf };
}

type Parents = ReturnType<typeof useParents>;

/** The line naming the row's parent, linked to its row when that row is shown. */
function parentNote(row: Familiar, { links, matching, keyOf }: Parents, show: (key: string) => void): NameNote | undefined {
  const parent = links.get(row);
  const name = parent ? familiarName(parent) : row.parentName;
  if (!name) return undefined;
  const relation = row.session ? LINEAGE_TEXT.startedBy : LINEAGE_TEXT.subagentOf;
  const onShow = parent && matching.has(parent) ? () => show(keyOf(parent)) : undefined;
  return { text: `${relation} ${name}`, node: <ParentNote relation={relation} name={name} onShow={onShow} /> };
}

/** A subagent's worktree with a known parent is told by its id rather than its path. */
function noteLocation(row: Familiar, { links }: Parents): string | undefined {
  const known = !row.session && (links.has(row) || Boolean(row.parentName));
  return (known && subagentId(row)) || familiarLocation(row);
}

/** The name cell under a grouping without trees. */
function noteParts(parents: Parents, show: (key: string) => void): NameParts {
  return {
    secondary: (row) => noteLocation(row, parents),
    note: (row) => parentNote(row, parents, show),
    anchor: parents.keyOf,
  };
}

interface ViewProps extends Props {
  parents: Parents;
  focus: ReturnType<typeof useRowFocus>;
}

function BucketTable({ rows, unattached, actions, parents, focus, groupBy }: ViewProps & { groupBy: BucketGroupBy }) {
  return (
    <GroupedDataTable
      label={FAMILIAR_TEXT.table}
      className={TABLE_CLASS}
      columns={familiarColumns(actions, noteParts(parents, focus.show))}
      groups={familiarGroups(rows, unattached, groupBy)}
      rowKey={parents.keyOf}
      isSelected={(row) => parents.keyOf(row) === focus.focused}
      groupAction={(group: FamiliarGroup) => <PruneGroup group={group} actions={actions} />}
    />
  );
}

/** The collapsed rows, by key, and a way to open or close one. */
function useCollapsed() {
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set<string>());
  const toggle = useCallback((key: string) => {
    setCollapsed((current) => {
      const next = new Set(current);
      if (!next.delete(key)) next.add(key);
      return next;
    });
  }, []);
  return { collapsed, toggle };
}

/** A tree row's second line: what it is, and whether it left its parent's repository. */
function treeLocation(row: Familiar, node: TreeRow | undefined, parents: Parents): string | undefined {
  if (!node) return noteLocation(row, parents);
  const agent = row.session ? undefined : subagentId(row);
  const what = agent ? `${LINEAGE_TEXT.subagentWorktree} · ${agent}` : familiarLocation(row);
  return node.otherRepo ? `${what} · ${LINEAGE_TEXT.otherRepo}` : what;
}

function treeParts(nodes: ReadonlyMap<Familiar, TreeRow>, parents: Parents, show: (key: string) => void, toggle: (key: string) => void): NameParts {
  return {
    ...noteParts(parents, show),
    wide: true,
    secondary: (row) => treeLocation(row, nodes.get(row), parents),
    note: (row) => (nodes.has(row) ? undefined : parentNote(row, parents, show)),
    leading: (row) => {
      const node = nodes.get(row);
      const parent = parents.links.get(row);
      return (
        node && (
          <TreeLead
            node={node}
            name={familiarName(row)}
            parentName={parent && familiarName(parent)}
            onToggle={() => toggle(parents.keyOf(row))}
          />
        )
      );
    },
    after: (row) => {
      const node = nodes.get(row);
      return node?.attention && <TreeTrail node={node} />;
    },
  };
}

const counted = (count: number, noun: string) => `${count} ${noun}${count === 1 ? '' : 's'}`;

function LineageTable({ allRows, actions, parents, focus }: ViewProps) {
  const { collapsed, toggle } = useCollapsed();
  const { trees, treeCount, ended, flat } = buildLineage(allRows, parents.matching, collapsed);
  const nodes = new Map(trees.map((node) => [node.row, node]));
  const named = new Set(ended.flatMap((parent) => parent.rows));
  const started = trees.map((node) => node.row).filter((row) => !named.has(row));
  const groups: DataGroup<Familiar>[] = [
    {
      name: FAMILIAR_TEXT.trees,
      countLabel: `${counted(treeCount, 'tree')}, ${counted(started.length, 'row')}`,
      rows: started,
    },
    ...ended.map(({ name, rows }) => ({ name: `${LINEAGE_TEXT.startedByGroup} ${name}`, rows: [...rows] })),
    { name: FAMILIAR_TEXT.noParent, rows: flat },
  ];
  return (
    <GroupedDataTable
      label={FAMILIAR_TEXT.table}
      className={TABLE_CLASS}
      columns={familiarColumns(actions, treeParts(nodes, parents, focus.show, toggle))}
      groups={groups.filter((group) => group.rows.length > 0)}
      rowKey={parents.keyOf}
      isSelected={(row) => parents.keyOf(row) === focus.focused}
      isDimmed={(row) => nodes.get(row)?.dimmed === true}
    />
  );
}

/** Lineage with no row under another or under a name: the rows in one list, without groups. */
function FlatTable({ rows, unattached, actions, parents, focus }: ViewProps) {
  return (
    <DataTable
      label={FAMILIAR_TEXT.table}
      className={TABLE_CLASS}
      columns={familiarColumns(actions, noteParts(parents, focus.show))}
      rows={[...rows, ...unattached]}
      rowKey={parents.keyOf}
      isSelected={(row) => parents.keyOf(row) === focus.focused}
    />
  );
}

export function FamiliarTable(props: Props) {
  const parents = useParents(props);
  const focus = useRowFocus();
  const view = { ...props, parents, focus };
  const { groupBy } = props;
  let table;
  if (groupBy !== 'lineage') table = <BucketTable {...view} groupBy={groupBy} />;
  else if (parents.links.size > 0 || props.allRows.some((row) => row.parentName)) table = <LineageTable {...view} />;
  else table = <FlatTable {...view} />;
  return <div ref={focus.container}>{table}</div>;
}
