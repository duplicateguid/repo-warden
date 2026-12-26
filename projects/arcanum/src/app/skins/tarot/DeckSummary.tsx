/** The face-down deck at the end of the Tarot spread: what is in it and when it is next dealt. */
import { Sparkle } from 'lucide-react';
import type { RefreshStatus } from '../../api/client';
import { AWAITING_FIRST_REFRESH } from '../../lib/refreshText';
import type { DeckSummaryProps } from '../deckSummary';
import { CARD_FONT, FRAME_INK } from '../primitives/cardParts';

const DECK_LABEL = 'Deck summary';
const MINUTE_MS = 60_000;
const CAPTION = 'text-[11px] uppercase tracking-wider text-[var(--arc-text-muted)]';
// The cards under the top one, lowest first, each shifted so its edge shows.
const BENEATH = ['translate-x-2 translate-y-2', 'translate-x-1 translate-y-1'];

/** When the next background refresh falls due, or nothing when refreshing is off. */
export function nextRefreshText(status: RefreshStatus | null, now: number): string | undefined {
  if (!status?.enabled) return undefined;
  if (status.running) return 'Refreshing now';
  if (!status.lastRefreshed) return AWAITING_FIRST_REFRESH;
  const dueMs = new Date(status.lastRefreshed).getTime() + status.interval * MINUTE_MS - now;
  return dueMs > 0 ? `Next refresh in ${Math.ceil(dueMs / MINUTE_MS)}m` : 'Next refresh due';
}

function Count({ value, label }: Readonly<{ value: number; label: string }>) {
  return (
    <p className="flex flex-col items-center">
      <span className={`${CARD_FONT} text-3xl leading-none`}>{value}</span>
      <span className={CAPTION}>{label}</span>
    </p>
  );
}

export function DeckSummary({ repositoryCount, pinnedCount, refreshStatus }: Readonly<DeckSummaryProps>) {
  const next = nextRefreshText(refreshStatus, Date.now());
  return (
    <aside aria-label={DECK_LABEL} className="relative h-full min-h-[23rem] pb-2 pr-2 text-[var(--arc-text-primary)]">
      {BENEATH.map((offset) => (
        <div key={offset} aria-hidden="true" data-testid="deck-back" className={`arc-paper absolute inset-0 bottom-2 right-2 rounded-lg ${offset}`} />
      ))}
      <div className="arc-paper relative h-full rounded-lg p-1.5">
        <div className={`flex h-full flex-col items-center justify-center gap-4 rounded-sm border-2 ${FRAME_INK} p-3 text-center`}>
          <Sparkle aria-hidden="true" className="h-8 w-8" />
          <Count value={repositoryCount} label={repositoryCount === 1 ? 'Repository' : 'Repositories'} />
          <Count value={pinnedCount} label="Pinned" />
          {next && <p className={CAPTION}>{next}</p>}
        </div>
      </div>
    </aside>
  );
}
