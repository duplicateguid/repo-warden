/**
 * What the pane shows in place of the details while several rows are selected:
 * how many, which, and the removal of their worktrees. The pane's ground,
 * border and shadow are the skin stylesheets'.
 */
import { cn } from '@loom/utils';
import type { Familiar } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { worktreeNeedsForce } from './bulkRemoval';
import { familiarName } from './familiarRows';
import { StateGlyph } from './StateGlyph';

export const BULK_SELECTION_LABEL = 'Selected familiars';

export interface FamiliarBulkSelectionProps {
  rows: ReadonlyArray<Familiar>;
  /** A removal is under way or being confirmed. */
  busy: boolean;
  onRemove: (force: boolean) => void;
  className?: string;
}

export function FamiliarBulkSelection({ rows, busy, onRemove, className }: Readonly<FamiliarBulkSelectionProps>) {
  const count = rows.length;
  const needsForce = rows.some(({ worktree }) => worktree && worktreeNeedsForce(worktree));
  return (
    <aside aria-label={BULK_SELECTION_LABEL} className={cn('arc-surface arc-familiar-pane text-xs', className)}>
      <h2 className="text-sm font-semibold leading-5">{count} selected</h2>
      <div role="group" aria-label="Actions" className="mt-3 flex flex-wrap gap-1.5">
        <button type="button" onClick={() => onRemove(false)} disabled={busy} className={accentAction('red', 'sm')}>
          Remove {count}
        </button>
        {needsForce && (
          <button type="button" onClick={() => onRemove(true)} disabled={busy} className={accentAction('red', 'sm')}>
            Force remove {count}
          </button>
        )}
      </div>
      <ul className="mt-3 space-y-1 border-t border-[var(--arc-border)] pt-2">
        {rows.map((row) => (
          <li key={row.id} className="flex min-w-0 items-start gap-2">
            <StateGlyph state={row.state} className="mt-0.5" />
            {/* Long branch names differ at their ends, so they wrap rather than being cut there. */}
            <span className="line-clamp-3 min-w-0 break-all" title={familiarName(row)}>
              {familiarName(row)}
            </span>
          </li>
        ))}
      </ul>
    </aside>
  );
}
