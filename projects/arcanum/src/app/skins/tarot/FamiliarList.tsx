/**
 * The Tarot Familiars list: the shared table on the open page, as the pull
 * request list draws its own, with a sigil over the words that stand in for it.
 */
import { Cat } from 'lucide-react';
import { FAMILIAR_TEXT, FamiliarTable, familiarStatus } from '../../components/familiar/FamiliarTable';
import type { FamiliarListProps } from '../../views/useFamiliars';
import { Surface } from '../primitives/Surface';

type Props = Readonly<FamiliarListProps>;

function LoadError({ error, onRetry }: Props) {
  return (
    <Surface role="alert" className="text-center">
      <p className="text-xs text-[var(--arc-accent-red)]">{error}</p>
      <button type="button" onClick={onRetry} className="mt-2 text-xs underline">
        {FAMILIAR_TEXT.retry}
      </button>
    </Surface>
  );
}

function Status({ text }: Readonly<{ text: string }>) {
  return (
    <Surface className="text-center">
      <Cat aria-hidden="true" className="mx-auto mb-2 h-8 w-8 text-[var(--arc-text-muted)]" />
      <p className="text-xs">{text}</p>
    </Surface>
  );
}

export function FamiliarList(props: Props) {
  const { totalCount, error } = props;
  // A failed refresh keeps the rows it already has.
  if (error && totalCount === 0) return <LoadError {...props} />;

  const status = familiarStatus(props);
  return (
    <div className="space-y-4">
      {error && <LoadError {...props} />}
      {status ? (
        <Status text={status} />
      ) : (
        <Surface aria-label={FAMILIAR_TEXT.table}>
          <FamiliarTable {...props} />
        </Surface>
      )}
    </div>
  );
}
