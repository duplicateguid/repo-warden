import { useCallback, useState } from 'react';
import { RefreshCw } from 'lucide-react';
import { useVisibleInterval } from '../../hooks/useVisibleInterval';
import { TOOLBAR_ICON, toolbarIconButton } from '../../lib/controls';
import { formatRelativeTime } from '../../lib/relativeTime';

const CLOCK_MS = 10_000;
export const REFRESH_LABEL = 'Refresh instruction files';

/** "Checked 2m ago", kept current while the app is visible. */
function CheckedAt({ at }: Readonly<{ at: string }>) {
  const [, setTick] = useState(0);
  useVisibleInterval(useCallback(() => setTick((tick) => tick + 1), []), CLOCK_MS);
  return (
    <p className="text-[11px] text-[var(--arc-text-tertiary)]" title={new Date(at).toLocaleString()}>
      Checked {formatRelativeTime(at)}
    </p>
  );
}

/** When the instruction files were last read, and the button that reads them again. */
export function InstructionsRefresh({ at, busy, onRefresh }: Readonly<{ at?: string; busy: boolean; onRefresh: () => void }>) {
  return (
    <>
      {at && <CheckedAt at={at} />}
      <button
        type="button"
        onClick={onRefresh}
        disabled={busy}
        className={`${toolbarIconButton()} !h-7`}
        aria-label={REFRESH_LABEL}
        title={REFRESH_LABEL}
      >
        <RefreshCw className={`${TOOLBAR_ICON} ${busy ? 'animate-spin' : ''}`} />
      </button>
    </>
  );
}
