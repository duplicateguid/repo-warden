import { RefreshCw } from 'lucide-react';
import { useCallback, useState, type ReactNode } from 'react';
import { toast } from 'sonner';
import { api } from '../../api/client';
import { useVisibleInterval } from '../../hooks/useVisibleInterval';
import { TOOLBAR_ICON, toolbarIconButton } from '../../lib/controls';
import { errorMessage } from '../../lib/errorMessage';

const CLOCK_MS = 1000;
/**
 * The server publishes only changes, so an unchanged page is re-read to keep
 * "sessions checked" the age of the last check, not of the last change.
 */
export const RELOAD_MS = 10_000;
const REFRESH_LABEL = 'Refresh Familiars';
const REFRESH_FAILED = 'Failed to refresh familiars';

const MINUTE = 60;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** "2s ago", "4m ago", "3h ago", "5d ago"; never negative. */
function ageOf(at: string): string {
  const seconds = Math.max(0, Math.floor((Date.now() - Date.parse(at)) / 1000));
  if (seconds < MINUTE) return `${seconds}s ago`;
  if (seconds < HOUR) return `${Math.floor(seconds / MINUTE)}m ago`;
  if (seconds < DAY) return `${Math.floor(seconds / HOUR)}h ago`;
  return `${Math.floor(seconds / DAY)}d ago`;
}

/** Re-renders the caller every second while the app is visible. */
function useClock() {
  const [, setTick] = useState(0);
  useVisibleInterval(useCallback(() => setTick((tick) => tick + 1), []), CLOCK_MS);
}

function Times({ sessionsCheckedAt, worktreesReadAt }: Readonly<Pick<Props, 'sessionsCheckedAt' | 'worktreesReadAt'>>) {
  useClock();
  const times = [
    { label: 'Sessions checked', at: sessionsCheckedAt },
    { label: 'worktrees read', at: worktreesReadAt },
  ].filter((time): time is { label: string; at: string } => Boolean(time.at));
  // Stacked: side by side, the two do not fit on the line with the filter pills.
  return (
    <p className="flex flex-col text-right text-[11px] leading-[14px] text-[var(--arc-text-tertiary)]">
      {times.map(({ label, at }) => (
        <span key={label} title={new Date(at).toLocaleString()}>
          {label} {ageOf(at)}
        </span>
      ))}
    </p>
  );
}

interface Props {
  /** RFC 3339; absent when nothing has been read. */
  sessionsCheckedAt?: string;
  worktreesReadAt?: string;
  /** Loads the rows and times again. */
  onReload: () => void;
  /** Actions drawn after the refresh button. */
  children?: ReactNode;
}

/**
 * How old the Familiars data is, and the button that reads it again. Aligned to
 * the right end of whatever filter bar holds it.
 */
export function FamiliarFreshness({ sessionsCheckedAt, worktreesReadAt, onReload, children }: Readonly<Props>) {
  const [refreshing, setRefreshing] = useState(false);
  useVisibleInterval(onReload, RELOAD_MS);

  const refresh = async () => {
    setRefreshing(true);
    try {
      await api.refreshFamiliars();
    } catch (err) {
      toast.error(`${REFRESH_FAILED}: ${errorMessage(err, String(err))}`);
    }
    setRefreshing(false);
    // Even a failed refresh may have listed the worktrees again.
    onReload();
  };

  return (
    <div className="ml-auto flex items-center gap-2 whitespace-nowrap">
      <Times sessionsCheckedAt={sessionsCheckedAt} worktreesReadAt={worktreesReadAt} />
      <button
        type="button"
        onClick={() => void refresh()}
        disabled={refreshing}
        className={`${toolbarIconButton()} !h-7`}
        aria-label={REFRESH_LABEL}
        title={REFRESH_LABEL}
      >
        <RefreshCw className={`${TOOLBAR_ICON} ${refreshing ? 'animate-spin' : ''}`} />
      </button>
      {children}
    </div>
  );
}
