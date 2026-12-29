/**
 * The Tarot state filter: a small parchment card per state, its glyph in an
 * arched night window over the count and name. The chosen card has the gilt rim
 * of the active dock card.
 *
 * The count is set in the UI font with lining figures: the card font's old-style
 * 1 reads as the letter I.
 */
import { cn } from '@loom/utils';
import { Sparkle } from 'lucide-react';
import { STATE_FILTER_LABEL, stateFilterOptions, type StateFilterOption } from '../../components/familiar/stateFilter';
import { StateGlyph } from '../../components/familiar/StateGlyph';
import type { FamiliarStateFilterProps } from '../../views/useFamiliars';
import { paperClassName } from '../primitives/cardParts';

function StateCard({ state, label, count, pressed, choose }: Readonly<StateFilterOption>) {
  return (
    <button
      type="button"
      onClick={choose}
      aria-pressed={pressed}
      aria-label={`${label} ${count}`}
      // `data-pinned` is the card finish's gilt rim (skins/tarot-cards.css).
      data-pinned={pressed || undefined}
      className={cn(paperClassName(true), 'arc-state-card flex w-[76px] shrink-0 flex-col items-center gap-0.5 rounded-md px-1 pt-1.5 pb-1 text-[var(--arc-text-primary)]')}
    >
      <span aria-hidden="true" className="arc-arch arc-state-window flex h-8 w-[30px] items-center justify-center">
        {state ? <StateGlyph state={state} /> : <Sparkle className="h-3.5 w-3.5 text-[var(--arc-accent-gold)]" />}
      </span>
      <span className="arc-state-count text-[17px] font-semibold leading-tight lining-nums tabular-nums">{count}</span>
      <span className="whitespace-nowrap text-[9px] font-semibold uppercase leading-tight tracking-[0.06em]">{label}</span>
    </button>
  );
}

export function FamiliarStateFilter(props: Readonly<FamiliarStateFilterProps>) {
  return (
    <div role="group" aria-label={STATE_FILTER_LABEL} className="flex flex-wrap items-end gap-2 pb-1">
      {stateFilterOptions(props).map((option) => (
        <StateCard key={option.label} {...option} />
      ))}
    </div>
  );
}
