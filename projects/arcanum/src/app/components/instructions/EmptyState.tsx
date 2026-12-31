import { FileX2 } from 'lucide-react';
import type { InstructionToolHome } from '../../api/client';
import { TOOLBAR_SECONDARY } from '../../lib/controls';

interface Props {
  /** The directories that were looked for, as shown to the user. */
  homes: ReadonlyArray<InstructionToolHome>;
  /** Looks for them again. */
  onRetry: () => void;
  busy: boolean;
}

/** What the Familiars page shows, greyed, when neither tool is set up here. */
export function EmptyState({ homes, onRetry, busy }: Readonly<Props>) {
  return (
    <div className="m-4 flex flex-col items-center gap-3 rounded-md border border-dashed border-[var(--arc-border)] bg-[var(--arc-bg-alt)] px-6 py-12 text-center">
      <FileX2 aria-hidden="true" className="h-8 w-8 text-[var(--arc-text-muted)]" />
      <h2 className="text-sm font-semibold text-[var(--arc-text-secondary)]">
        Neither Claude Code nor GitHub Copilot is set up on this machine
      </h2>
      <p className="max-w-md text-xs text-[var(--arc-text-secondary)]">
        Arcanum looked for {homes.map((home) => home.dir).join(' and ')} and found neither. Run either tool once, then look again.
      </p>
      <button type="button" onClick={onRetry} disabled={busy} className={TOOLBAR_SECONDARY}>
        Look again
      </button>
    </div>
  );
}
