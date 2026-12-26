/**
 * The Ledger Familiars table: one grouped table on the shared worktree columns,
 * with the unattached sessions as its last group.
 */
import { familiarColumns } from '../../components/familiar/familiarColumns';
import { familiarGroups } from '../../components/familiar/familiarRows';
import type { FamiliarListProps } from '../../views/useFamiliars';
import { GroupedDataTable } from '../primitives/DataTable';

type Props = Readonly<FamiliarListProps>;

const TABLE_LABEL = 'Familiars';
const LOADING_TEXT = 'Loading familiars…';
const RETRY_TEXT = 'Retry';
const UNAVAILABLE_TEXT = 'No agent session registry was found on this machine.';
const NONE_TEXT = 'No agent sessions or worktrees';
const NO_MATCH_TEXT = 'Nothing matches the filters';

/** What to say instead of, or above, the table. */
function statusText({ rows, unattached, totalCount, available, loading }: Props): string | undefined {
  if (loading && totalCount === 0) return LOADING_TEXT;
  if (!available) return UNAVAILABLE_TEXT;
  if (totalCount === 0) return NONE_TEXT;
  return rows.length + unattached.length === 0 ? NO_MATCH_TEXT : undefined;
}

function LoadError({ error, onRetry }: Props) {
  return (
    <div role="alert" className="py-4 text-center text-xs">
      <p className="text-[var(--arc-accent-red)]">{error}</p>
      <button type="button" onClick={onRetry} className="mt-2 text-[var(--arc-accent-cyan)] hover:underline">
        {RETRY_TEXT}
      </button>
    </div>
  );
}

export function FamiliarList(props: Props) {
  const { rows, unattached, groupBy, totalCount, error, actions } = props;
  // A failed refresh keeps the rows it already has.
  if (error && totalCount === 0) return <LoadError {...props} />;

  const status = statusText(props);
  return (
    <>
      {error && <LoadError {...props} />}
      {status ? (
        <p className="py-8 text-center text-xs text-[var(--arc-text-tertiary)]">{status}</p>
      ) : (
        <GroupedDataTable
          label={TABLE_LABEL}
          className="[&_table]:min-w-[56rem]"
          columns={familiarColumns(actions)}
          groups={familiarGroups(rows, unattached, groupBy)}
          rowKey={(row) => row.id}
        />
      )}
    </>
  );
}
