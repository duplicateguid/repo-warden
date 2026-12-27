import { Link } from 'react-router';
import { COUNTED_GROUP, familiarsLink } from '../components/familiar/familiarsLink';
import { StateGlyph } from '../components/familiar/StateGlyph';

/** Familiars with the "needs you" pill pressed. */
export const SUMMONS_PATH = familiarsLink({ state: 'needs-you', group: COUNTED_GROUP });

/** `Summons: 2 agent sessions waiting for you`. */
export function summonsLabel(count: number): string {
  return `Summons: ${count} agent ${count === 1 ? 'session' : 'sessions'} waiting for you`;
}

/**
 * The header's Summons count: how many agent sessions are waiting for the user,
 * as a link to those sessions. It is not drawn while none is waiting.
 */
export function SummonsIndicator({ count }: Readonly<{ count: number }>) {
  if (count <= 0) return null;
  const label = summonsLabel(count);
  return (
    <Link
      to={SUMMONS_PATH}
      aria-label={label}
      title={label}
      className="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-md border border-[var(--arc-accent-gold)]/40 bg-[var(--arc-accent-gold)]/10 px-2.5 text-sm font-semibold text-[var(--arc-text-primary)] transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] hover:bg-[var(--arc-accent-gold)]/20"
    >
      {/* The link's own name already says what the shape stands for. */}
      <span aria-hidden="true" className="flex">
        <StateGlyph state="needs-you" />
      </span>
      <span className="tabular-nums">{count}</span>
    </Link>
  );
}
