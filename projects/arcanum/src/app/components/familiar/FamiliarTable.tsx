/**
 * The Familiars table and the words that stand in for it, shared by every
 * skin's presenter: one table on the shared worktree columns, grouped by state,
 * repository, origin or lineage. A skin only chooses what surrounds it.
 */
import { useCallback, useMemo } from 'react';
import type { Familiar } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { DataTable, GroupedDataTable, type DataGroup } from '../../skins/primitives/DataTable';
import type { FamiliarActions } from '../../views/familiars/useFamiliarActions';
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
import { useRowSelection } from './useRowSelection';

type Props = Readonly<FamiliarListProps>;

export const FAMILIAR_TEXT = {
  table: 'Familiars',
  loading: 'Loading familiars…',
  retry: 'Retry',
  unavailable: 'No agent session registry was found on this machine.',
  none: 'No agent sessions or worktrees',
  noMatch: 'Nothing matches the filters',
  prune: 'Prune',
  selectHint: 'Ctrl/Cmd-click or Space selects several rows, Shift-click a range; Escape returns to one.',
  trees: 'Started by a session',
  noParent: 'No known parent',
  faded: 'Faded rows do not match the filters. They show what started the rows under them.',
} as const;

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

/** What every grouping reads about who started whom. */
function useParents({ rows, unattached, allRows }: Props) {
  const { keys, links } = useMemo(() => ({ keys: familiarKeys(allRows), links: linkParents(allRows) }), [allRows]);
  const matching = useMemo(() => new Set([...rows, ...unattached]), [rows, unattached]);
  const keyOf = useCallback((row: Familiar) => keys.get(row) ?? row.id, [keys]);
  return { keys, links, matching, keyOf };
}

type Parents = ReturnType<typeof useParents>;

type Show = (row: Familiar) => void;

/** The line naming the row's parent, linked to its row when that row is shown. */
function parentNote(row: Familiar, { links, matching }: Parents, show: Show): NameNote | undefined {
  const parent = links.get(row);
  const name = parent ? familiarName(parent) : row.parentName;
  if (!name) return undefined;
  const relation = row.session ? LINEAGE_TEXT.startedBy : LINEAGE_TEXT.subagentOf;
  const onShow = parent && matching.has(parent) ? () => show(parent) : undefined;
  return { text: `${relation} ${name}`, node: <ParentNote relation={relation} name={name} onShow={onShow} /> };
}

/** A subagent's worktree with a known parent is told by its id rather than its path. */
function noteLocation(row: Familiar, { links }: Parents): string | undefined {
  const known = !row.session && (links.has(row) || Boolean(row.parentName));
  return (known && subagentId(row)) || familiarLocation(row);
}

/** The name cell under a grouping without trees. */
function noteParts(parents: Parents, show: Show): NameParts {
  return {
    secondary: (row) => noteLocation(row, parents),
    note: (row) => parentNote(row, parents, show),
  };
}

interface ViewProps extends Props {
  parents: Parents;
  selection: ReturnType<typeof useRowSelection>;
}

/** What every one of the tables is given. */
function tableProps({ parents, selection }: ViewProps) {
  return {
    label: FAMILIAR_TEXT.table,
    rowKey: parents.keyOf,
    isSelected: selection.isSelected,
    rowProps: selection.rowProps,
    hint: FAMILIAR_TEXT.selectHint,
  };
}

function BucketTable(view: ViewProps & { groupBy: BucketGroupBy }) {
  const { rows, unattached, actions, parents, selection, wide, groupBy } = view;
  return (
    <GroupedDataTable
      {...tableProps(view)}
      columns={familiarColumns(wide, noteParts(parents, selection.show))}
      groups={familiarGroups(rows, unattached, groupBy)}
      groupAction={(group: FamiliarGroup) => <PruneGroup group={group} actions={actions} />}
    />
  );
}

/** A tree row's second line: what it is, and its parent's repository when that is another one. */
function treeLocation(row: Familiar, node: TreeRow | undefined, parents: Parents): string | undefined {
  if (!node) return noteLocation(row, parents);
  const agent = row.session ? undefined : subagentId(row);
  const what = agent ? `${LINEAGE_TEXT.subagentWorktree} · ${agent}` : familiarLocation(row);
  if (node.parentRepo === undefined) return what;
  return `${what} · ${LINEAGE_TEXT.parentIn} ${node.parentRepo || LINEAGE_TEXT.noRepo}`;
}

function treeParts(nodes: ReadonlyMap<Familiar, TreeRow>, parents: Parents, show: Show, toggle: Show): NameParts {
  return {
    ...noteParts(parents, show),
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
            onToggle={() => toggle(row)}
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

/** A lineage group, which counts its matching rows and, apart from them, the faded ones over them. */
function lineageGroup(name: string, rows: ReadonlyArray<Familiar>, matches: string, matching: ReadonlySet<Familiar>): DataGroup<Familiar> {
  const faded = rows.filter((row) => !matching.has(row)).length;
  if (faded === 0) return { name, rows, countLabel: matches };
  return { name, rows, countLabel: `${matches} + ${faded} faded`, title: FAMILIAR_TEXT.faded };
}

function LineageTable(view: ViewProps) {
  const { allRows, parents, selection, wide, collapsed, onToggleCollapsed } = view;
  const { trees, treeCount, treeMatches, ended, flat } = buildLineage(allRows, parents.matching, collapsed);
  const nodes = new Map(trees.map((node) => [node.row, node]));
  const named = new Set(ended.flatMap((parent) => parent.rows));
  const started = trees.map((node) => node.row).filter((row) => !named.has(row));
  const groups: DataGroup<Familiar>[] = [
    lineageGroup(FAMILIAR_TEXT.trees, started, `${counted(treeCount, 'tree')}, ${counted(treeMatches, 'row')}`, parents.matching),
    ...ended.map(({ name, rows, matches }) =>
      lineageGroup(`${LINEAGE_TEXT.startedByGroup} ${name}`, rows, `${matches}`, parents.matching),
    ),
    { name: FAMILIAR_TEXT.noParent, rows: flat },
  ];
  return (
    <GroupedDataTable
      {...tableProps(view)}
      columns={familiarColumns(wide, treeParts(nodes, parents, selection.show, onToggleCollapsed))}
      groups={groups.filter((group) => group.rows.length > 0)}
      isDimmed={(row) => nodes.get(row)?.dimmed === true}
    />
  );
}

/** Lineage with no row under another or under a name: the rows in one list, without groups. */
function FlatTable(view: ViewProps) {
  const { rows, unattached, parents, selection, wide } = view;
  return (
    <DataTable
      {...tableProps(view)}
      columns={familiarColumns(wide, noteParts(parents, selection.show))}
      rows={[...rows, ...unattached]}
    />
  );
}

export function FamiliarTable(props: Props) {
  const parents = useParents(props);
  const selection = useRowSelection(props, parents.keyOf);
  const view = { ...props, parents, selection };
  const { groupBy } = props;
  let table;
  if (groupBy !== 'lineage') table = <BucketTable {...view} groupBy={groupBy} />;
  else if (parents.links.size > 0 || props.allRows.some((row) => row.parentName)) table = <LineageTable {...view} />;
  else table = <FlatTable {...view} />;
  return <div ref={selection.container}>{table}</div>;
}
