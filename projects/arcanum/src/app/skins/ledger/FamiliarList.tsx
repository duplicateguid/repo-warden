/**
 * The Ledger Familiars list: the shared table, bare on the page, with plain
 * text where there is nothing to list.
 */
import { FAMILIAR_TEXT, FamiliarTable, familiarStatus } from '../../components/familiar/FamiliarTable';
import type { FamiliarListProps } from '../../views/useFamiliars';

type Props = Readonly<FamiliarListProps>;

function LoadError({ error, onRetry }: Props) {
  return (
    <div role="alert" className="py-4 text-center text-xs">
      <p className="text-[var(--arc-accent-red)]">{error}</p>
      <button type="button" onClick={onRetry} className="mt-2 text-[var(--arc-accent-cyan)] hover:underline">
        {FAMILIAR_TEXT.retry}
      </button>
    </div>
  );
}

export function FamiliarList(props: Props) {
  const { totalCount, error } = props;
  // A failed refresh keeps the rows it already has.
  if (error && totalCount === 0) return <LoadError {...props} />;

  const status = familiarStatus(props);
  return (
    <>
      {error && <LoadError {...props} />}
      {status ? <p className="py-8 text-center text-xs text-[var(--arc-text-tertiary)]">{status}</p> : <FamiliarTable {...props} />}
    </>
  );
}
