/**
 * The Familiars table and the words that stand in for it, shared by every
 * skin's presenter: one grouped table on the shared worktree columns, with the
 * unattached sessions as its last group. A skin only chooses what surrounds it.
 */
import { accentAction } from '../../lib/controls';
import { GroupedDataTable } from '../../skins/primitives/DataTable';
import type { FamiliarActions } from '../../views/useFamiliarActions';
import type { FamiliarListProps } from '../../views/useFamiliars';
import { familiarColumns } from './familiarColumns';
import { familiarGroups, isPrunable, type FamiliarGroup } from './familiarRows';

type Props = Readonly<FamiliarListProps>;

export const FAMILIAR_TEXT = {
  table: 'Familiars',
  loading: 'Loading familiars…',
  retry: 'Retry',
  unavailable: 'No agent session registry was found on this machine.',
  none: 'No agent sessions or worktrees',
  noMatch: 'Nothing matches the filters',
  prune: 'Prune',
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

export function FamiliarTable({ rows, unattached, groupBy, actions }: Props) {
  return (
    <GroupedDataTable
      label={FAMILIAR_TEXT.table}
      className="[&_table]:min-w-[56rem]"
      columns={familiarColumns(actions)}
      groups={familiarGroups(rows, unattached, groupBy)}
      rowKey={(row) => row.id}
      groupAction={(group: FamiliarGroup) => <PruneGroup group={group} actions={actions} />}
    />
  );
}
