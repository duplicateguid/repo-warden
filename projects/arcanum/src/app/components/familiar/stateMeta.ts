/**
 * How worktree states, origins and "in state" times are worded and coloured.
 * Shared by the state glyph and the worktree tables.
 */
import type { Origin } from '../../api/client';
import { WORKTREE_STATES, type WorktreeState } from '../../lib/familiar-constants';

export interface StateMeta {
  label: string;
  /** Urgency rank; the lower the number, the more urgent. */
  order: number;
  /** Theme variable of the glyph. Skins remap it to an ink on parchment. */
  colorVar: string;
}

const MUTED_INK = '--arc-text-muted';

const meta = (state: WorktreeState, label: string, colorVar: string): StateMeta => ({
  label,
  order: WORKTREE_STATES.indexOf(state),
  colorVar,
});

export const STATE_META: Record<WorktreeState, StateMeta> = {
  'needs-you': meta('needs-you', 'Needs you', '--arc-accent-gold'),
  active: meta('active', 'Active', '--arc-accent-green'),
  resting: meta('resting', 'Resting', '--arc-accent-cyan'),
  'at-risk': meta('at-risk', 'At risk', '--arc-accent-red'),
  parked: meta('parked', 'Parked', '--arc-text-secondary'),
  landed: meta('landed', 'Landed', MUTED_INK),
  orphaned: meta('orphaned', 'Orphaned', MUTED_INK),
};

export const ORIGIN_LABELS: Record<Origin, string> = {
  'claude-desktop': 'Claude desktop',
  'claude-cli': 'Claude CLI',
  claude: 'Claude',
  user: 'You',
  unknown: 'Unknown',
};

/** Shown where a row has no value. */
export const NO_VALUE = '—';

const MINUTE_MS = 60_000;
const MINUTES_PER_HOUR = 60;
const HOURS_PER_DAY = 24;

/**
 * How long ago an RFC 3339 time was, as the "in state" column words it:
 * `<1 min`, `12 min`, `3 h` or `9 d`, always rounded down. A missing or
 * unreadable time gives {@link NO_VALUE}; a time in the future gives `<1 min`.
 */
export function formatInState(since: string | undefined, now: number = Date.now()): string {
  const started = since ? Date.parse(since) : Number.NaN;
  if (Number.isNaN(started)) return NO_VALUE;
  const minutes = Math.floor((now - started) / MINUTE_MS);
  if (minutes < 1) return '<1 min';
  if (minutes < MINUTES_PER_HOUR) return `${minutes} min`;
  const hours = Math.floor(minutes / MINUTES_PER_HOUR);
  if (hours < HOURS_PER_DAY) return `${hours} h`;
  return `${Math.floor(hours / HOURS_PER_DAY)} d`;
}
